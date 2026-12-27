"""Trace the archived 1610 lighting paths with fake peripherals, never USB.

Run from the repository root with the same Unicorn library as verify_side_lights.
Addresses are offsets into these exact images. No routines from the PC updater
run here. Storage and peripheral calls are intercepted, not timed or executed.
"""

from hashlib import sha256
from io import BytesIO
from struct import unpack_from
from zipfile import ZipFile

from unicorn import UC_HOOK_CODE, UC_HOOK_MEM_WRITE
from unicorn.arm_const import (
    UC_ARM_REG_LR,
    UC_ARM_REG_PC,
    UC_ARM_REG_R0,
    UC_ARM_REG_R1,
    UC_ARM_REG_R2,
)

from verify_side_lights import (
    ARCHIVE, SHA256, BASE, RED, REPORT, call, capture, chip, render, reports,
)

RF_PENDING = 0x200E6
RF_QUEUE = 0x20151
LED_PENDING = 0x20022
TIMER_ENABLE = 0xF0C48
SCAN_PORT = 0xF872C


def stub(u, address, size, context):
    tag, events, storage = context
    dest, buf, length = (u.reg_read(r) for r in (UC_ARM_REG_R0, UC_ARM_REG_R1, UC_ARM_REG_R2))
    if tag == "store":
        assert length == 512
        storage[dest] = bytes(u.mem_read(buf, length))
        events.append((tag, dest, length))
    elif tag == "load":
        assert length == 512
        u.mem_write(buf, storage[dest])
        events.append((tag, dest, length))
    elif tag == "prepare":
        events.append((tag, dest))
    elif tag == "config":
        assert length == 32
        events.append((tag, dest, bytes(u.mem_read(buf, length))))
    u.reg_write(UC_ARM_REG_R0, 0)
    u.reg_write(UC_ARM_REG_PC, u.reg_read(UC_ARM_REG_LR))


def monitor(u, access, address, size, value, events):
    events.append(("timer" if address == TIMER_ENABLE else "scan", value))


def intercept(u, targets, events, storage):
    for offset, tag in targets.items():
        u.hook_add(UC_HOOK_CODE, stub, (tag, events, storage), BASE+offset, BASE+offset)


def isolated_triggers(rf, frames):
    triggers = []
    for i, frame in enumerate(frames):
        rf.mem_write(0x20000, bytes(0x10000))
        rf.mem_write(REPORT, frame)
        call(rf, 0x9904)
        if rf.mem_read(RF_PENDING, 1)[0]:
            triggers.append(i)
    assert triggers == [6, 11]
    print("Independent reports setting the RF pending flag: RGB[6], mode[2] (zero based).")


def check_zone_config(rf, events):
    for zone in (7, 8):
        events.clear()
        rf.mem_write(0x20000, bytes(0x10000))
        header = bytes([zone, 7, 10, 20, 9, 128, 64, 168])
        rf.mem_write(REPORT, header + bytes([255 - sum(header) % 256]) + bytes(55))
        call(rf, 0x9904)
        assert rf.mem_read(0x200DA, 1)[0] == 1
        assert not rf.mem_read(RF_PENDING, 1)[0]
        call(rf, 0x857E)
        call(rf, 0x857E)
        assert not rf.mem_read(0x200DA, 1)[0]
        assert len(events) == 14
        for i, (kind, address, data) in enumerate(events):
            assert kind == "config" and address == 0x1028000 + i*32
            assert data == rf.mem_read(0x2366C + i*32, 32)
        assert rf.mem_read(RF_QUEUE, 1)[0] & 2
    print("Both zone presets entered the separate configuration routine (14 x 32 bytes).")


def transfer(rf, events, storage, sink, frames, split=False):
    rf.mem_write(0x20000, bytes(0x10000))
    events.clear()
    packets = []
    for i, frame in enumerate(frames):
        rf.mem_write(REPORT, frame)
        call(rf, 0x9904)
        # Synthetic scheduling extremes. We make no assumption about the real
        # interval between a report, the RF task and the serial transmitter.
        if not split and i != len(frames)-1:
            continue
        if not rf.mem_read(RF_PENDING, 1)[0]:
            continue
        assert not (rf.mem_read(RF_QUEUE, 1)[0] & 0x20)
        call(rf, 0x8B8C)
        assert rf.mem_read(RF_PENDING, 1)[0] == 1
        assert not (rf.mem_read(RF_QUEUE, 1)[0] & 0x20)
        call(rf, 0x8B8C)
        assert not rf.mem_read(RF_PENDING, 1)[0]
        assert rf.mem_read(RF_QUEUE, 1)[0] & 0x20
        assert events[-2:] == [("prepare", 0x1090000), ("store", 0x1090000, 512)]
        record = storage[0x1090000]
        assert record[-2:] == b"\x55\xaa"
        sink.clear()
        # The serial receiver and the time it might take are not simulated.
        # Verify a busy link really stalls the next packet before modelling
        # an idle link. The RF task itself sets the pending queue bit.
        if packets:
            assert rf.mem_read(0x255B0, 1)[0] == 1
            call(rf, 0xE38A)
            assert rf.mem_read(RF_QUEUE, 1)[0] & 0x20
            assert not rf.mem_read(0x20150, 1)[0] & 1
            rf.mem_write(0x255B0, bytes(1))
        call(rf, 0xE38A)
        call(rf, 0xDFB0)
        assert len(sink) == 509 and sink[3] == 6
        assert sink[4:-1] == record[:504] and sink[-1] == sum(sink[1:-1]) % 256
        packets.append(bytes(sink))
    return packets


def led_save(led, events, storage, packet):
    events.clear()
    render(led, packet)
    assert led.mem_read(LED_PENDING, 1)[0] == 1
    led.mem_write(TIMER_ENABLE, (16).to_bytes(4, "little"))
    call(led, 0x05B4)
    assert events == [
        ("timer", 0), ("scan", 63), ("prepare", 0x1049200),
        ("store", 0x1049200, 512), ("timer", 16),
    ], events
    assert not led.mem_read(LED_PENDING, 1)[0]
    assert storage[0x1049200][:504] == packet[4:-1]
    assert storage[0x1049200][-2:] == b"\xab\x58"
    before = list(events)
    call(led, 0x05B4)
    assert before == events
    # Simulate a reload using only the bytes collected by the storage stub.
    led.mem_write(0x20000, bytes(0x10000))
    call(led, 0x04E6)
    assert events[-1] == ("load", 0x1049200, 512)
    assert led.mem_read(0x20088, 378) == packet[4:382]
    assert led.mem_read(0x20288, 126) == packet[382:-1]


def main():
    if not __debug__:
        raise RuntimeError("Run this check with assertions enabled")
    raw = ARCHIVE.read_bytes()
    if sha256(raw).hexdigest() != SHA256:
        raise ValueError("Unknown image, do not reuse these offsets")
    with ZipFile(BytesIO(raw)) as z:
        usb = z.read("usb.bin")
        rf = chip(z.read("rf.bin"))
        image = z.read("mled.bin")
        led = chip(image)
    assert usb[0x3530:0x3532] == bytes([18, 1])
    vid, pid, rev = unpack_from("<HHH", usb, 0x3538)
    assert (vid, pid, rev) == (0x342D, 0xE3D8, 0x0103)
    print(f"Archived USB descriptor {vid:04X}:{pid:04X}, bcdDevice {rev:04X}.")
    # Thumb switch helper at 0x7224 uses an unsigned count and a default entry.
    size = image[0x54E8]
    destinations = [0x54E8 + 2*b for b in image[0x54E9:0x54EA+size]]
    assert size == 19 and destinations[-1] == 0x5522
    assert len(set(destinations[:-1])) == size
    print("LED base dispatch: 19 fixed entries, default returns without a new effect.")
    assert image[0x77E6:0x77EE] == b"TIM_Cmd\0"
    events, storage, sink = [], {}, bytearray()
    intercept(rf, {0xB00C:"skip", 0x6782:"skip", 0xBD8C:"skip",
                  0xFF74:"skip", 0x100E8:"config", 0x101AC:"skip",
                  0x101EC:"prepare", 0x10210:"store"}, events, storage)
    rf.hook_add(UC_HOOK_CODE, capture, sink, BASE+0xA7D2, BASE+0xA7D2)
    led.mem_map(0xF0000, 0x10000)
    for address in (TIMER_ENABLE, SCAN_PORT):
        led.hook_add(UC_HOOK_MEM_WRITE, monitor, events, address, address)
    intercept(led, {0x7540:"prepare", 0x7568:"store", 0x7504:"load"}, events, storage)
    frames = list(reports([0, 45, 89, 128, 138], 1, RED))
    isolated_triggers(rf, frames)
    check_zone_config(rf, events)
    merged = transfer(rf, events, storage, sink, frames)
    assert len(merged) == 1
    assert merged[0][4:7] == RED and merged[0][382] == 1
    print("Batched schedule: one RF record, one type-6 packet.")
    split = transfer(rf, events, storage, sink, frames, split=True)
    assert len(split) == 2 and split[1] == merged[0]
    assert split[0][4:382] == split[1][4:382]
    assert split[0][382:-1] == bytes(126) and split[0] != split[1]
    print("Separated schedule: new RGB with previous modes, then new RGB with new modes.")
    for packet in split:
        led_save(led, events, storage, packet)
    print("Both LED packets paused timer 1, wrote 0x3f to the scan port, requested a 512-byte store and resumed the timer. Both records reloaded.")
    # The first 112 bytes of staging double as RGB and mode pages. Compare
    # the isolated last mode report to the state after an intervening RGB load.
    mixed = transfer(rf, events, storage, sink, frames[:9] + frames[-1:])
    assert mixed[0][382:494] == frames[0][8:] + frames[1][8:]
    assert mixed[0][382:494] != merged[0][382:494]
    print("Last mode page after RGB alone: earlier mode bytes came from RGB staging.")
    # A second identical table may still trigger the tasks, even if the
    # resulting message is byte-for-byte identical to the previous one.
    repeated = transfer(rf, events, storage, sink, frames + frames, split=True)
    assert repeated == split + [merged[0], merged[0]]
    print("Repeating the same table in the separated schedule retriggered both RF storage calls.")
    # A *different* archived handler changes one existing key's RGB. Check
    # whether sidestepping RF storage also avoids the LED storage routine.
    # Confine these trials to known keys in synthetic memory.
    for slot in (0, 9, 89):
        rf.mem_write(0x20000, bytes(0x10000))
        rf.mem_write(0x239AC+slot, bytes([1]))
        header = bytes([0x14, 0, slot, 0, 0, 0, 0])
        rf.mem_write(REPORT, header + bytes([255-sum(header)]) + RED + bytes(53))
        call(rf, 0x9904)
        assert not rf.mem_read(RF_PENDING, 1)[0]
        assert rf.mem_read(RF_QUEUE, 1)[0] & 0x20
        sink.clear()
        call(rf, 0xE38A)
        call(rf, 0xDFB0)
        assert len(sink) == 509 and sink[3] == 6
        assert sink[4+3*slot:7+3*slot] == RED and sink[382+slot] == 1
        led_save(led, events, storage, bytes(sink))
    print("Three single-key updates bypassed RF storage but each reached the LED timer pause and storage path.")
    print("No hardware I/O. Storage and serial boundaries were simulated.")


if __name__ == "__main__":
    main()
