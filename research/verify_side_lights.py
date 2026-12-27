"""Offline side-light experiment for the archived GMMK 3 PRO HE 75 Wireless ANSI.

Run from the repository root, with assertions enabled. No device I/O.
"""

from hashlib import sha256
from io import BytesIO
from pathlib import Path
from zipfile import ZipFile

from unicorn import UC_ARCH_ARM, UC_HOOK_CODE, UC_MODE_MCLASS, UC_MODE_THUMB, Uc
from unicorn.arm_const import UC_ARM_REG_LR, UC_ARM_REG_PC, UC_ARM_REG_R1, UC_ARM_REG_SP

ARCHIVE = (
    Path(__file__).resolve().parents[1]
    / "bin/firmware-reference/GMMK3PROHE75WirelessANSI/1610.zip"
)
SHA256 = "d6e19b2e83a58deef55d7c03482a2178aafc8f3039de3a46d362460453798395"
BASE = 0x01010200
STOP = 0x01010000
REPORT = 0x23AAC
SERIAL = 0x20306
SCENE = 0x211BA
CONFIG = 0x2149A
RED = bytes([255, 0, 0])
BLUE = bytes([0, 0, 255])


def chip(image):
    u = Uc(UC_ARCH_ARM, UC_MODE_MCLASS | UC_MODE_THUMB)
    u.mem_map(STOP, 0x20000)
    u.mem_write(BASE, image)
    u.mem_map(0x20000, 0x10000)
    return u


def call(u, offset, end=STOP):
    u.reg_write(UC_ARM_REG_SP, 0x2FFE0)
    u.reg_write(UC_ARM_REG_LR, STOP | 1)
    u.emu_start((BASE + offset) | 1, end, count=300000)
    assert u.reg_read(UC_ARM_REG_PC) == end, hex(u.reg_read(UC_ARM_REG_PC))


def reports(slots, mode, colour):
    # Match protocol.PerKeyFrames, excluding the host's zero report ID.
    rgb, modes = bytearray(168 * 3), bytearray(168)
    for slot in slots:
        rgb[3 * slot : 3 * slot + 3] = colour
        modes[slot] = mode
    for page in range(9):
        yield (
            bytes([12, 0, 128, 1, page, 0, 0, 114 - page])
            + rgb[56 * page : 56 * (page + 1)]
        )
    for page in range(3):
        yield (
            bytes([81, page, 0, 0, 0, 0, 0, 174 - page])
            + modes[56 * page : 56 * (page + 1)]
        )


def capture(u, address, size, out):
    # Substitute a byte sink for the peripheral, preserving the caller's return.
    out.append(u.reg_read(UC_ARM_REG_R1) & 255)
    u.reg_write(UC_ARM_REG_PC, u.reg_read(UC_ARM_REG_LR))


def transmit(rf, out, slots=(), mode=0, colour=RED):
    out.clear()
    rf.mem_write(0x20000, bytes(0x10000))
    for frame in reports(slots, mode, colour):
        rf.mem_write(REPORT, frame)
        call(rf, 0x9904)  # RF report dispatcher, including header validation
    assert rf.mem_read(0x200E6, 1) == b"\x01"
    # Request the per-key transfer from the message builder in an idle state.
    rf.mem_write(0x20151, b"\x20")
    call(rf, 0xE38A)
    call(rf, 0xDFB0)
    assert len(out) == 509 and out[:4] == bytes.fromhex("55 fa 01 06")
    assert out[-1] == sum(out[1:-1]) % 256
    return bytes(out)


def render(led, packet, gradient=False):
    led.mem_write(0x20000, bytes(0x10000))
    led.mem_write(SERIAL, packet)
    led.mem_write(0x2002C, len(packet).to_bytes(4, "little"))
    led.mem_write(0x205BE, b"\x01\x02")  # Complete message ready to process
    call(led, 0x0ABC, BASE + 0x0B30)
    assert led.mem_read(0x20088, 378) == packet[4:382]
    assert led.mem_read(0x20288, 126) == packet[382:-1]
    # Seed a Static base (blue or gradient) and sample breathing at full intensity.
    led.mem_write(CONFIG + 8, bytes([1, 7, 8 if gradient else 9, 0, 100]))
    led.mem_write(CONFIG + 0x1B, BLUE)
    led.mem_write(0x20051, bytes([100]))
    call(led, 0x54CE)
    call(led, 0x6BD4)
    matrix = led.mem_read(SCENE, 8 * 21 * 4)
    return {divmod(i, 21): bytes(matrix[4 * i : 4 * i + 3]) for i in range(8 * 21)}


def check_presets(rf):
    # Example Glorious settings, 100% brightness, 50% speed. Profile zero.
    for state, prefix in [
        ("old off", "08 00 0a 14 08 ff 00 00"),
        ("new off", "08 00 0a 00 09 00 00 00"),
        ("on", "08 01 0a 14 08 ff 00 00"),
    ]:
        rf.mem_write(0x20000, bytes(0x10000))
        header = bytes.fromhex(prefix)
        report = header + bytes([255 - (sum(header) % 256)]) + bytes(55)
        rf.mem_write(REPORT, report)
        call(rf, 0x9904)
        assert rf.mem_read(0x23683, 1) == header[1:2]
        assert rf.mem_read(0x2368D, 6) == header[2:]
        print(
            f"Side preset {state}: stored effect {header[1]}, brightness {header[3]}/20"
        )


def main():
    if not __debug__:
        raise RuntimeError("Enable assertions for this experiment")
    raw = ARCHIVE.read_bytes()
    if sha256(raw).hexdigest() != SHA256:
        raise ValueError("Different archive, cannot reuse firmware offsets")
    with ZipFile(BytesIO(raw)) as z:
        rf = chip(z.read("rf.bin"))
        image = z.read("mled.bin")
        led = chip(image)
    out = bytearray()
    rf.hook_add(UC_HOOK_CODE, capture, out, BASE + 0xA7D2, BASE + 0xA7D2)
    check_presets(rf)
    reference = transmit(rf, out)
    assert reference[4:-1] == bytes(504)
    assert transmit(rf, out, range(128, 158), 1, bytes(3)) == reference
    print(
        "The complete black side override and an empty overlay produced identical packets."
    )
    scene = render(led, reference)
    # Cross-check the two outside columns of Static against the 12-entry
    # edge coordinate table referenced by LED routines at 0x65e8 and 0x6f2c.
    edges = [tuple(image[i : i + 2]) for i in range(0x8308, 0x8320, 2)]
    assert len(set(edges)) == 12
    gradient = render(led, reference, gradient=True)
    for column, group in [(0, edges[:6]), (16, edges[6:])]:
        pos = 0x78EC + 16 * column
        assert [tuple(image[i : i + 2]) for i in range(pos, pos + 12, 2)] == group
        assert all(scene[p] == BLUE for p in group)
        assert len({gradient[p] for p in group}) == 1
        print(f"Static column {column}: {group} RGB {gradient[group[0]].hex()}")
    assert gradient[edges[0]] != gradient[edges[6]]

    for mode in (1, 2):
        targets = {}
        for slot in range(168):
            packet = transmit(rf, out, [slot], mode)
            expected = bytearray(reference)
            if slot < 126:
                expected[4 + 3 * slot : 7 + 3 * slot] = RED
                expected[382 + slot] = mode
                expected[-1] = sum(expected[1:-1]) % 256
            assert packet == expected, (mode, slot)
            result = render(led, packet)
            changed = [p for p in scene if scene[p] != result[p]]
            assert len(changed) <= 1 and not set(edges).intersection(changed)
            if changed:
                assert result[changed[0]] == RED
                targets[slot] = changed[0]
        assert targets[0] == (0, 0) and targets[9] == (3, 1) and targets[89] == (5, 14)
        assert all(i < 90 for i in targets)
        print(
            f"Mode {mode}: 168 trials, {len(targets)} responding slots, "
            f"{len(set(targets.values()))} distinct matrix positions, no edge changes."
        )
        assert len(targets) == 82 and len(set(targets.values())) == 81
    print(
        "Only slots 0-125 made it into the selected RF message. All 30 side candidates were absent."
    )


if __name__ == "__main__":
    main()
