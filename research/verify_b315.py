"""Offline lighting audit of the 3794:B315 revision of Glorious package 1610.

The other 1610.zip in the same directory is for an older revision. Offsets
below refer only to the pinned images. No USB, updater, or network access.
The emulator substitutes RAM for the serial link and storage peripherals.
"""

from hashlib import sha256
from io import BytesIO
from struct import unpack_from
from zipfile import ZipFile

from unicorn import UC_HOOK_CODE, UC_HOOK_MEM_READ, UC_HOOK_MEM_WRITE
from unicorn.arm_const import (
    UC_ARM_REG_LR, UC_ARM_REG_PC, UC_ARM_REG_R0, UC_ARM_REG_R1, UC_ARM_REG_R2,
)

from verify_side_lights import ARCHIVE, BASE, call, capture, chip, reports

PACKAGE = ARCHIVE.with_name("1610-updater.zip")
DIGEST = "cd195846cbdc44c6b18fe78af753f30a82d0d36e129ecbb2b4f57fc76db1dbc3"
UPDATER = ARCHIVE.with_name("updater-reference.zip")
UPDATER_DIGEST = "b599978eb14565396e604eb5e8315a2d1e508dd3936bd3eed24a3051c7e4c115"
HOST = 0x23DA8
PENDING = 0x200E6
QUEUE = 0x20151
SERIAL = 0x20348
LED_PENDING = 0x20022
RGB = 0x20088
MODES = 0x20288
CONFIG = 0x214DC
SCENE = 0x20E0C
TIMER = 0xF0C48
SCAN = 0xF872C
RF_RECORD = 0x1090000
LED_RECORD = 0x1049200
BLACK = bytes(3)
WHITE = bytes([255, 255, 255])
SIDES = set(range(128, 148))


def images():
    if UPDATER.is_file():
        raw = UPDATER.read_bytes()
        if sha256(raw).hexdigest() != UPDATER_DIGEST:
            raise ValueError("The optional updater reference has changed")
        with ZipFile(BytesIO(raw)) as z:
            # Only inspect literal bytes. Do not extract or run the updater.
            data = z.read("Glorious_upgrade_tool.exe")
            assert b"https://muninn.nyc3.digitaloceanspaces.com/Staging/Glorious_Core/GMMK3_HE" in data
            assert b"0xb315" in data and b"0x3794" in data
            info = z.read("driver.proto").split(b"message UpgradeInfo {")[1].split(b"}")[0]
            assert b"upgrade_method" in info and b"web_path" not in info
        print("Verified optional updater archive and embedded reference URL by static inspection.")
    raw = PACKAGE.read_bytes()
    if sha256(raw).hexdigest() != DIGEST:
        raise ValueError("Wrong 1610 archive. Offsets cannot be reused.")
    with ZipFile(BytesIO(raw)) as z:
        return [z.read(f + ".bin") for f in ("usb", "rf", "mled")]


def serial_packet(kind, payload=b""):
    body = (len(payload) + 2).to_bytes(2, "little") + bytes([kind]) + payload
    return bytes([0x55]) + body + bytes([sum(body) % 256])


def versions(usb, rf, led):
    assert usb[0x3A48:0x3A4A] == bytes([18, 1])
    assert unpack_from("<HHH", usb, 0x3A50) == (0x3794, 0xB315, 0x0104)
    assert "GMMK 3 PRO HE Wireless (75%)".encode("utf-16le") in usb
    assert unpack_from("<HHH", usb, 0x3A3C) == (0x3794, 0xB304, 0x0104)
    r = chip(rf)
    dispatch(r, bytes.fromhex("80 00 00 00 00 00 00 7f") + bytes(56))
    assert r.mem_read(HOST, 3) == bytes.fromhex("80 02 02")
    l = chip(led)
    receive(l, serial_packet(2))
    assert l.mem_read(0x205AC, 6) == bytes.fromhex("44 05 82 00 04 01")
    print("USB descriptor 3794:B315 bcdDevice=0104, alternate B304. RFv202 and LEDv104 from emulated replies.")
    table = led[0x543C:0x5451]
    assert table[0] == 19 and len(set(table[1:-1])) == 19
    assert 0x543C + table[-1]*2 == 0x5476
    assert led[0x78DA:0x78E2] == b"TIM_Cmd\0"
    assert unpack_from("<I", led, 0xF4)[0] == BASE + 0x3F4 + 1
    # Storage primitives are intercepted by the emulator. Inspect their
    # interrupt mask / unmask pairs separately in the pinned image.
    for start, end in ((0x763C, 0x7652), (0x7668, 0x7682)):
        assert led[start:start+2] == bytes.fromhex("72 b6")
        assert led[end:end+2] == bytes.fromhex("62 b6")
    print("19 fixed effect entries including Off, followed by the default return.")


def dispatch(cpu, frame):
    assert len(frame) == 64
    cpu.mem_write(HOST, frame)
    call(cpu, 0x9D44)


def receive(cpu, packet):
    # Receive bookkeeping overlaps the tail of a full message in the RAM
    # model. Only use fixtures with zero padding at those positions.
    assert not any(packet[0x20600-SERIAL:0x20608-SERIAL])
    cpu.mem_write(SERIAL, packet)
    cpu.mem_write(0x2002C, len(packet).to_bytes(4, "little"))
    cpu.mem_write(0x20600, bytes([1, 2]))
    call(cpu, 0x0AC4, BASE + 0x0B30)


def hook(u, pc, size, context):
    tag, lab = context
    a, b, n = [u.reg_read(reg) for reg in (UC_ARM_REG_R0, UC_ARM_REG_R1, UC_ARM_REG_R2)]
    if tag == "serial":
        assert n == 704
        lab.wire.extend(u.mem_read(b, n))
    elif tag == "store":
        assert n == 1024 and a in (RF_RECORD, LED_RECORD)
        lab.records[a] = bytes(u.mem_read(b, n))
        lab.events.append((tag, a))
    elif tag == "load":
        assert n == 1024 and a in lab.records
        u.mem_write(b, lab.records[a])
        lab.events.append((tag, a))
    elif tag == "prepare":
        lab.events.append((tag, a))
    elif tag == "zone":
        assert n == 32
        lab.events.append((tag, a, bytes(u.mem_read(b, n))))
    u.reg_write(UC_ARM_REG_R0, 0)
    u.reg_write(UC_ARM_REG_PC, u.reg_read(UC_ARM_REG_LR))


def monitor(u, access, address, size, value, lab):
    lab.events.append(("timer" if address == TIMER else "scan", value))


class Lab:
    def __init__(self, rf, led):
        self.rf, self.led = chip(rf), chip(led)
        self.wire, self.events, self.records = bytearray(), [], {}
        self.coords = [tuple(led[j:j+2]) for j in range(0x8414, 0x843C, 2)]
        assert len(set(self.coords)) == 20
        self.led.mem_map(0xF0000, 0x10000)
        # Timers 0 and 1 initially enabled. Stub peripheral output and
        # delays, leaving the real scan interrupt and timer changes intact.
        self.led.mem_write(TIMER, (17).to_bytes(4, "little"))
        self.rf.hook_add(UC_HOOK_CODE, capture, self.wire, BASE+0xAC12, BASE+0xAC12)
        for addr in (TIMER, SCAN):
            self.led.hook_add(UC_HOOK_MEM_WRITE, monitor, self, addr, addr)
        for cpu, routines in (
            (self.rf, {0xB44C: "skip", 0x6B50: "skip", 0xC1CC: "skip", 0xAB52: "serial",
                       0x103B4: "skip", 0x10528: "zone", 0x105EC: "skip",
                       0x1062C: "prepare", 0x10650: "store"}),
            (self.led, {0x7634: "prepare", 0x765C: "store", 0x75F8: "load",
                        0x25D4: "skip", 0x2570: "skip", 0x2550: "skip", 0x1608: "skip"}),
        ):
            for offset, tag in routines.items():
                cpu.hook_add(UC_HOOK_CODE, hook, (tag, self), BASE+offset, BASE+offset)

    def send(self, direct=False):
        self.events.clear()
        r = self.rf
        if not direct:
            assert r.mem_read(PENDING, 1)[0] == 1
            call(r, 0x8FBE)
            call(r, 0x8FBE)
            assert self.events == [("prepare", RF_RECORD), ("store", RF_RECORD)]
            assert self.records[RF_RECORD][-2:] == bytes.fromhex("55 aa")
        assert r.mem_read(PENDING, 1)[0] == 0 and r.mem_read(QUEUE, 1)[0] & 32
        # Assume an idle serial link between packets. No physical timing implied.
        r.mem_write(0x258AC, bytes(1))
        self.wire.clear()
        call(r, 0xE7B8)
        call(r, 0xE3F0)
        packet = bytes(self.wire)
        assert len(packet) == 709 and packet == serial_packet(6, packet[4:-1])
        if not direct:
            assert self.records[RF_RECORD][:704] == packet[4:-1]
        receive(self.led, packet)
        assert self.led.mem_read(LED_PENDING, 1)[0] == 1
        assert self.led.mem_read(RGB, 704) == packet[4:-1]
        return packet

    def store(self, packet):
        self.events.clear()
        call(self.led, 0x05BA)
        assert self.events == [
            ("timer", 1), ("scan", 63), ("prepare", LED_RECORD),
            ("store", LED_RECORD), ("timer", 17),
        ], self.events
        assert self.records[LED_RECORD][:704] == packet[4:-1]
        assert self.records[LED_RECORD][-2:] == bytes.fromhex("ab 59")
        assert self.led.mem_read(LED_PENDING, 1)[0] == 0
        self.events.clear()
        call(self.led, 0x05BA)
        assert not self.events

    def reload(self, packet):
        self.led.mem_write(0x20000, bytes(65536))
        call(self.led, 0x04E6)
        assert self.events == [("load", LED_RECORD)]
        assert self.led.mem_read(RGB, 704) == packet[4:-1]

    def bars(self, level=100):
        u = self.led
        u.mem_write(SCENE, bytes(8*21*6))
        u.mem_write(CONFIG+9, bytes([7]))
        u.mem_write(CONFIG+24, bytes([1]))
        u.mem_write(0x20051, bytes([level]))
        self.events.clear()
        call(u, 0x03F4)  # vector -> 0x2CB6 -> 0x2ADC -> 0x6C2C
        assert self.events == [
            ("timer", 1), ("scan", 63), ("timer", 0), ("timer", 1), ("timer", 17),
        ], self.events
        scene = u.mem_read(SCENE, 8*21*6)
        # 0x2D84 uses different fixed-point gains on the red and G/B lanes.
        values = (unpack_from("<HHH", scene, (i*21+j)*6) for i, j in self.coords)
        return [bytes((r >> 7, g >> 8, b >> 8)) for r, g, b in values]

    def table(self, lit, colour, mode=1):
        # Use black for unlit visible LEDs. Unused entries and the badge
        # default to zero in the test fixture.
        rgb = list(reports(lit, mode, colour))[:9]
        modes = list(reports(SIDES.union(lit), mode, BLACK))[9:]
        for frame in rgb + modes:
            dispatch(self.rf, frame)
        return self.send()

    def single(self, slot, colour):
        # Exercise the RF handler on an existing static table in the emulator.
        assert slot in SIDES
        header = bytes([0x14, 0, slot, 0, 0, 0, 0])
        self.events.clear()
        dispatch(self.rf, header + bytes([255-sum(header)]) + colour + bytes(53))
        assert not self.events and not self.rf.mem_read(PENDING, 1)[0]
        assert self.rf.mem_read(QUEUE, 1)[0] & 32


def scheduling(rf, led):
    # Vary the time at which each task is serviced, not its machine code.
    group = Lab(rf, led)
    split = Lab(rf, led)
    frames = list(reports({128, 138}, 1, WHITE))
    for lab, indices in ((group, (11,)), (split, (8, 11))):
        packets = []
        for _ in range(2):
            for i, frame in enumerate(frames):
                dispatch(lab.rf, frame)
                if i in indices:
                    p = lab.send()
                    lab.store(p)
                    packets.append(p)
        if lab is group:
            assert packets[0] == packets[1]
            final = packets[0]
        else:
            assert packets[0][4:516] == final[4:516]
            assert packets[0][516+128] == 0 and final[516+128] == 1
            assert packets[1:] == [final]*3
    print("Grouped vs split service: 1 vs 2 LED pauses per edit, including a duplicate edit.")
    # Synthetic delay of LED storage only. The PC has no such switch here.
    lab = Lab(rf, led)
    first = lab.table({128, 138}, WHITE)
    assert lab.bars()[0:2] == [WHITE, BLACK]
    receive(lab.led, serial_packet(5, bytes(4)))
    assert lab.led.mem_read(LED_PENDING, 1)[0] == 1
    second = lab.table({129, 139}, WHITE)
    assert first != second and LED_RECORD not in lab.records
    assert lab.bars()[0:2] == [BLACK, WHITE]
    lab.store(second)
    lab.reload(second)
    assert lab.bars()[0:2] == [BLACK, WHITE]
    print("Two updates before LED save: RAM changed twice, one timer pause, only the last state reloaded.")
    # Two direct edits can share a packet only if the sender has not
    # serviced the queue yet. Contrast that with an intervening send.
    lab.store(lab.table(set(), WHITE))
    lab.single(128, WHITE)
    lab.single(138, WHITE)
    paired = lab.send(direct=True)
    assert lab.bars()[::10] == [WHITE, WHITE]
    lab.store(paired)
    lab.single(129, WHITE)
    call(lab.rf, 0xE7B8)  # the previous transfer is still busy
    assert lab.rf.mem_read(0x258AC, 1)[0] and lab.rf.mem_read(QUEUE, 1)[0] & 32
    left = lab.send(direct=True)
    assert lab.bars()[1::10] == [WHITE, BLACK]
    lab.store(left)
    lab.single(139, WHITE)
    right = lab.send(direct=True)
    assert lab.bars()[1::10] == [WHITE, WHITE]
    lab.store(right)
    print("Paired direct edits either shared a pause or exposed a left-only intermediate state and two pauses.")


def partial_pages(rf, led):
    # Valid slots for Esc, backquote, left Ctrl, space, backspace and badge.
    anchors = {0, 1, 5, 35, 79, 158}
    initial = list(reports(anchors | {128, 138}, 1, WHITE))[:9]
    initial += list(reports(anchors | SIDES, 1, BLACK))[9:]
    target = list(reports(anchors | {129, 139}, 1, WHITE))[:9]
    for pages in ((7,), (6, 7, 8), tuple(range(9))):
        lab = Lab(rf, led)
        for f in initial:
            dispatch(lab.rf, f)
        previous = lab.send()
        lab.store(previous)
        for i in pages:
            dispatch(lab.rf, target[i])
        if pages == (7,):
            assert lab.rf.mem_read(PENDING, 1)[0] == 0
            continue
        current = lab.send()
        assert current[516:684] == previous[516:684]
        assert current[478:481] == previous[478:481] == WHITE
        expected = [WHITE if i % 10 == 1 else BLACK for i in range(20)]
        assert lab.bars() == expected
        diff = sum(a != b for a, b in zip(previous[4:388], current[4:388]))
        assert diff == (35 if len(pages) == 3 else 0)
        if diff:
            assert current[4:7] != previous[4:7]  # Esc
        lab.store(current)
    print("RGB[7] alone did not trigger. RGB[6:9] changed 35 unrelated RGB bytes. All 9 kept them, still paused.")


def preset(lab, header):
    lab.wire.clear()
    lab.events.clear()
    lab.rf.mem_write(0x258AC, bytes(1))  # Idle serial link
    dispatch(lab.rf, header + bytes([255-sum(header)%256]) + bytes(55))
    assert lab.rf.mem_read(0x200DA, 1)[0] == 1
    assert not lab.rf.mem_read(PENDING, 1)[0]
    for _ in range(2):
        call(lab.rf, 0x8A0C)
    assert lab.events == [
        ("zone", 0x1028000+i, bytes(lab.rf.mem_read(0x238E8+i, 32)))
        for i in range(0, 448, 32)
    ]
    assert lab.rf.mem_read(QUEUE, 1)[0] & 2
    call(lab.rf, 0xEA2A)
    call(lab.rf, 0xE3F0)
    assert lab.wire == serial_packet(1, lab.wire[4:-1])
    receive(lab.led, bytes(lab.wire))
    assert not lab.led.mem_read(LED_PENDING, 1)[0]


def caps_preload(rf, led):
    lab = Lab(rf, led)
    off = bytes([7, 0, 10, 20, 9, 255, 0, 255])
    static = bytes([7, 7, 10, 20, 9, 0, 0, 0])
    preset(lab, off)
    # One complete red table as in the desktop adapter. Slot 3 is Caps Lock.
    frames = list(reports(set(range(128, 158)) | {3}, 1, bytes([128, 0, 0])))
    first = bytearray(frames[0])
    first[8 + 3*3] = 255
    frames[0] = bytes(first)
    for frame in frames:
        dispatch(lab.rf, frame)
    packet = lab.send()
    lab.store(packet)
    u = lab.led
    for step, on in enumerate((False, True, False, True, False)):
        if step:
            preset(lab, static if on else off)
        assert u.mem_read(RGB, 704) == packet[4:-1]
        u.mem_write(0x21E00, bytes([2 if on else 0]))  # Host lock bit
        call(u, 0x5422)  # Base effect
        call(u, 0x6B28)  # Key overrides
        keys = u.mem_read(0x211FC, 8*21*4)
        lit = {divmod(i, 21): bytes(keys[i*4:i*4+3]) for i in range(168) if any(keys[i*4:i*4+3])}
        assert lit == ({(3, 0): bytes([255, 0, 0])} if on else {}), lit
        u.mem_write(SCENE, bytes(8*21*6))
        call(u, 0x6C2C)  # Side overrides during the lit phase
        for i, j in lab.coords:
            rgb = unpack_from("<HHH", u.mem_read(SCENE + (i*21+j)*6, 6))
            assert rgb == ((128 << 7, 0, 0) if on else (0, 0, 0))
    print("Caps Lock: one hidden table, four preset-only toggles. Only slot 3 and the bars lit.")


def alternatives(rf, led):
    for zone in (7, 8):
        lab = Lab(rf, led)
        preset(lab, bytes([zone, 7 if zone == 7 else 1, 10, 20, 9, 128, 64, 168]))
    print("Both zone settings requested RF configuration storage (14 x 32 bytes), separate from type 6.")

    lab = Lab(rf, led)
    header = bytes.fromhex("0d 21 43 65 10 32 54")
    frame = header + bytes([255-sum(header)%256]) + bytes.fromhex("60 21 43 65") + bytes(52)
    dispatch(lab.rf, frame)
    assert lab.rf.mem_read(QUEUE, 1)[0] & 64 and not lab.rf.mem_read(PENDING, 1)[0]
    call(lab.rf, 0xE74E)
    call(lab.rf, 0xE3F0)
    levels = bytes(v if v <= 6 else 0 for b in frame[1:12] for v in (b & 15, b >> 4))[:21]
    assert lab.wire == serial_packet(7, levels)
    receive(lab.led, bytes(lab.wire))
    assert lab.led.mem_read(CONFIG+0x534, 21) == levels
    assert not lab.led.mem_read(LED_PENDING, 1)[0] and not any(lab.led.mem_read(RGB, 704))
    # Check for reads of these levels during a few ordinary effect passes.
    # This doesn't rule out other operating modes or input-dependent code.
    reads = set()

    def observe(u, access, address, size, value, data):
        reads.add(address)

    for fx in range(19):
        u = chip(led)
        u.hook_add(UC_HOOK_MEM_READ, observe, None, CONFIG+0x534, CONFIG+0x548)
        u.mem_write(CONFIG+8, bytes([1, fx, 9, 0, 100]))
        u.mem_write(CONFIG+24, bytes([1]))
        u.mem_write(CONFIG+27, WHITE)
        receive(u, bytes(lab.wire))
        for _ in range(3):
            call(u, 0x5422)
        call(u, 0x6C2C)
    assert not reads
    print("Type 7 carried 21 levels. No reads of them in the sampled 19 base effects or the normal side overlay.")

    # Only an internal message is exercised here. No known host equivalent.
    u = lab.led
    u.mem_write(CONFIG+8, bytes([1, 7, 9, 0, 100]))
    u.mem_write(CONFIG+24, bytes([1]))
    for colour in (WHITE, BLACK, bytes.fromhex("ff 00 00")):
        receive(u, serial_packet(8, colour))
        assert u.mem_read(CONFIG+27, 3) == colour
        call(u, 0x5422)
        assert u.mem_read(0x211FC, 3) == colour  # one sampled base pixel
        assert not u.mem_read(LED_PENDING, 1)[0] and not any(u.mem_read(RGB, 704))
    print("Internal type 8 changed a single base colour in Static without the overlay save flag.")


def ripple_bars(rf, led):
    """Sample the base matrix and inherited bar colours, before physical diffusion."""
    magenta = bytes.fromhex("ff 00 ff")
    badge = {(0, 14): magenta}
    for mode in (9, 8):  # Fixed colour, then Cycle
        lab = Lab(rf, led)
        u = lab.led

        def render():
            call(u, 0x5422)
            call(u, 0x6B28)
            pixels = u.mem_read(0x211FC, 8*21*4)
            return {divmod(i, 21): bytes(pixels[i*4:i*4+3]) for i in range(168)
                    if any(pixels[i*4:i*4+3])}

        # All lights on with only the badge set to a static colour.
        for frame in reports({158}, 1, magenta):
            dispatch(lab.rf, frame)
        lab.store(lab.send())
        # Send the Ripple and Glorious presets over the emulated serial link.
        for header in (bytes([7, 8, 0, 20, mode]) + magenta, bytes([8, 1, 10, 20, 8, 255, 0, 0])):
            lab.wire.clear()
            lab.rf.mem_write(0x258AC, bytes(1))
            dispatch(lab.rf, header + bytes([255-sum(header)%256]) + bytes(55))
            for routine in (0x8A0C, 0x8A0C, 0xEA2A, 0xE3F0):
                call(lab.rf, routine)
            assert lab.wire == serial_packet(1, lab.wire[4:-1])
            receive(u, bytes(lab.wire))
            assert not u.mem_read(LED_PENDING, 1)[0]
        assert render() == badge
        # Simulated matrix event for A, column 1, row 3. No host input.
        receive(u, serial_packet(4, bytes([0, 8]) + bytes(20)))
        assert (3, 1) in render()
        receive(u, serial_packet(4, bytes(22)))
        for _ in range(22):
            lit = render()
        for side in (lab.coords[:10], lab.coords[10:]):
            colours = [lit[pos] for pos in side if pos in lit]
            assert colours
            if mode == 9:
                assert all(r == b > 0 and g == 0 for r, g, b in colours)
            else:
                assert any(g > 0 or r != b for r, g, b in colours)
        for _ in range(105):
            last = render()
        assert last == badge
    print("Ripple: badge only at rest, both bars react to A in fixed and Cycle modes.")


def main():
    if not __debug__:
        raise RuntimeError("Run with assertions enabled")
    usb, rf, led = images()
    versions(usb, rf, led)
    lab = Lab(rf, led)
    triggers = []
    for i, frame in enumerate(reports([128, 138], 1, WHITE)):
        lab.rf.mem_write(PENDING, bytes(1))
        dispatch(lab.rf, frame)
        if lab.rf.mem_read(PENDING, 1)[0]:
            triggers.append(i)
    assert triggers == [8, 11]
    print("RF pending triggers: RGB[8] and mode[2] (zero based).")
    for mode in (1, 2):
        for index in range(30):
            packet = lab.table({128+index}, WHITE, mode)
            assert lab.bars() == [WHITE if j == index else BLACK for j in range(20)]
            lab.store(packet)
    print("60 per-slot trials, static and breathing at peak. Only slots 128-147 affect the side routine.")
    packet = lab.table(SIDES, WHITE, 2)
    for level in (0, 20, 50, 100):
        assert lab.bars(level) == [bytes([255*level//100]*3)]*20
    lab.store(packet)
    print("All 20 breathing overrides follow the same brightness sample.")
    palette = [WHITE, bytes.fromhex("00 cc ff"), bytes.fromhex("ad 55 ff"), bytes.fromhex("ff 76 1c")]
    for colour in palette:
        for step in range(1, 21):
            on = {128+i for i in range(20) if i%10 < step <= i%10+10}
            packet = lab.table(on, colour)
            assert lab.bars() == [colour if 128+i in on else BLACK for i in range(20)]
            lab.store(packet)
            if step == 10:
                lab.reload(packet)
                assert lab.bars() == [colour]*20
    print("80 synchronized states, RGB correct at all 1,600 side samples. Four full-bar states reloaded.")
    for i in range(20):
        lab.single(128+i, WHITE)
        packet = lab.send(direct=True)
        assert lab.bars() == [WHITE if j <= i else BLACK for j in range(20)]
        lab.store(packet)
    print("20 single RGB edits bypassed RF storage. All 20 still used LED timer pause and storage.")
    scheduling(rf, led)
    partial_pages(rf, led)
    caps_preload(rf, led)
    alternatives(rf, led)
    ripple_bars(rf, led)
    print("Storage calls captured in memory, not executed. No USB or firmware writes.")


if __name__ == "__main__":
    main()
