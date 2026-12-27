"""Offline sleep-timer audit of two pinned Glorious archives.

Run from the repository root. This has no HID, network or file-writing code.
Selected routines execute in an emulated CPU with synthetic RAM.
"""

from functools import lru_cache
from hashlib import sha256
from io import BytesIO
from itertools import product
from pathlib import Path
from struct import pack, unpack
from zipfile import ZipFile

from capstone import CS_ARCH_ARM, CS_GRP_JUMP, CS_MODE_MCLASS, CS_MODE_THUMB, Cs
from capstone.arm import ARM_OP_IMM, ARM_OP_MEM, ARM_OP_REG, ARM_REG_PC
from unicorn import (
    UC_ARCH_ARM,
    UC_HOOK_MEM_READ,
    UC_HOOK_MEM_WRITE,
    UC_MODE_MCLASS,
    UC_MODE_THUMB,
    UC_PROT_EXEC,
    UC_PROT_READ,
    Uc,
)
from unicorn.arm_const import (
    UC_ARM_REG_LR,
    UC_ARM_REG_PC,
    UC_ARM_REG_R0,
    UC_ARM_REG_R1,
    UC_ARM_REG_SP,
)

ROOT = Path(__file__).resolve().parents[1]
ARCHIVES = ROOT / "bin/firmware-reference/GMMK3PROHE75WirelessANSI"
DIGESTS = {
    "1610": "d6e19b2e83a58deef55d7c03482a2178aafc8f3039de3a46d362460453798395",
    "1733": "95e32932b546e7b80eae22e6b8e6cbe175fd8785d82427a7ed5ec281ca693822",
}
BASE = 0x01010200
STOP = 0x01010000
REPORT = 0x23AAC
TIMERS = 0x23694
IDLE = 0x095E
DISPATCH = 0x9904


def images():
    data = {}
    for name, digest in DIGESTS.items():
        path = ARCHIVES / (name + ".zip")
        raw = path.read_bytes()
        if sha256(raw).hexdigest() != digest:
            raise ValueError(f"{name}: different revision, offsets cannot be reused")
        with ZipFile(BytesIO(raw)) as archive:
            for entry in archive.namelist():
                part = archive.read(entry)
                data[name + "/" + entry] = part
                print(
                    f"{name}/{entry:10} {len(part):6} bytes  {sha256(part).hexdigest()}"
                )
    return data


def immediate_accesses(code, low, high):
    # Follow one literal-derived pointer at a time. No inference about indirect
    # calls, indexed accesses, pointer spills or aliasing through copies.
    decoder = Cs(CS_ARCH_ARM, CS_MODE_THUMB | CS_MODE_MCLASS)
    decoder.detail = True

    @lru_cache(None)
    def ins(addr):
        return next(decoder.disasm(code[addr : addr + 4], addr, 1), None)

    work = []
    # Thumb-1 LDR literal (including unaligned code locations).
    for pc in range(0, 0x10400, 2):
        op = int.from_bytes(code[pc : pc + 2], "little")
        if op >> 11 != 9:
            continue
        pos = ((pc + 4) & ~3) + 4 * (op & 255)
        ptr = int.from_bytes(code[pos : pos + 4], "little")
        if low - 512 <= ptr <= high + 512:
            work.append((pc + 2, ins(pc).operands[0].reg, ptr))
    seen, result = set(), set()
    while work:
        loc, reg, ptr = work.pop()
        if (loc, reg, ptr) in seen or not low - 512 <= ptr <= high + 512:
            continue
        seen.add((loc, reg, ptr))
        i = ins(loc)
        if not i:
            continue
        after = loc + i.size
        ops, op = i.operands, i.mnemonic
        for operand in ops:
            if (
                operand.type == ARM_OP_MEM
                and operand.mem.base == reg
                and not operand.mem.index
            ):
                target = ptr + operand.mem.disp
                size = 1 if op.endswith("b") else 2 if op.endswith("h") else 4
                if target <= high and target + size > low:
                    result.add((loc, op, target))
        if op in ("mov", "movs") and ops[1].type == ARM_OP_REG and ops[1].reg == reg:
            work.append((after, ops[0].reg, ptr))
        if (
            op in ("adds", "add", "subs", "sub")
            and ops[-1].type == ARM_OP_IMM
            and ops[-2].type == ARM_OP_REG
            and ops[-2].reg == reg
        ):
            amount = ops[-1].imm * (-1 if op.startswith("sub") else 1)
            work.append((after, ops[0].reg, ptr + amount))
        if op in ("bl", "blx"):
            if op == "bl" and ops[0].imm == 0xFE26:
                # Keil switch helper, table of unsigned halfword displacements.
                for j in range(code[after] + 1):
                    work.append((after + 2 * code[after + 1 + j], reg, ptr))
                continue
            if decoder.reg_name(reg) in ("r0", "r1", "r2", "r3", "ip", "lr"):
                continue
        elif i.group(CS_GRP_JUMP):
            if ops[-1].type == ARM_OP_IMM:
                work.append((ops[-1].imm, reg, ptr))
            if op in ("b", "b.w", "bx"):
                continue
        if op == "pop" and any(o.reg == ARM_REG_PC for o in ops):
            continue
        if reg not in i.regs_access()[1]:
            work.append((after, reg, ptr))
    return sorted(result)


class Bench:
    def __init__(self, code):
        self.cpu = u = Uc(UC_ARCH_ARM, UC_MODE_THUMB | UC_MODE_MCLASS)
        u.mem_map(STOP, 0x20000, UC_PROT_READ | UC_PROT_EXEC)
        u.mem_write(BASE, code)
        u.mem_map(0x20000, 0x10000)
        # Synthetic memory only. The high-mode branch stores a byte here.
        u.mem_map(0xF8000, 0x1000)
        self.reads = set()
        self.writes = set()
        u.hook_add(UC_HOOK_MEM_READ, self.record, self.reads, TIMERS, TIMERS + 7)
        u.hook_add(UC_HOOK_MEM_WRITE, self.record, self.writes, TIMERS, TIMERS + 7)
        self.clean_registers = u.context_save()

    @staticmethod
    def record(u, access, addr, size, value, dest):
        dest.add((u.reg_read(UC_ARM_REG_PC) - BASE, addr - TIMERS, size))

    def call(self, offset, stop=STOP, r0=0, r1=0):
        u = self.cpu
        u.context_restore(self.clean_registers)
        u.reg_write(UC_ARM_REG_R0, r0)
        u.reg_write(UC_ARM_REG_R1, r1)
        u.reg_write(UC_ARM_REG_SP, 0x2FFE0)
        u.reg_write(UC_ARM_REG_LR, STOP | 1)
        self.reads.clear()
        self.writes.clear()
        u.emu_start((BASE + offset) | 1, stop, count=1000)
        assert u.reg_read(UC_ARM_REG_PC) == stop

    def request(self, opcode, payload=b""):
        header = bytes([opcode]) + bytes(6) + bytes([255 - opcode])
        self.cpu.mem_write(REPORT, header + payload.ljust(56, b"\x00"))
        self.call(DISPATCH)
        return bytes(self.cpu.mem_read(REPORT + 1, 12))

    def set_fields(self, first, second, deep_a, deep_b):
        sent = pack("<6H", first, second, deep_a, deep_b, 777, 888)
        self.request(0x12, sent)
        assert self.cpu.mem_read(TIMERS, 8) == pack(
            "<4H", first, deep_a, second, deep_b
        )
        assert {offset for _, offset, _ in self.writes} == set(range(8))
        # Pre-fill bytes 9..12 to distinguish no write from writing zeros.
        reply = self.request(0x92, b"\x00" + b"\xa5" * 4)
        assert reply[:8] == sent[:8] and reply[8:] == b"\xa5" * 4
        assert {offset for _, offset, _ in self.reads} == set(range(8))

    def toggle_idle(self):
        # Internal action handler, case 16. Stop before the notification call.
        self.set_fields(420, 600, 65535, 1680)
        self.cpu.mem_write(0x2368A, b"\x00")
        for expected in (1800, 120):
            self.call(0x6A82, stop=BASE + 0x6D02, r0=16 << 8, r1=1)
            assert {offset for _, offset, _ in self.writes} == {0, 1, 4, 5}
            assert self.request(0x92)[:8] == pack(
                "<4H", expected, expected, 65535, 1680
            )
        print(
            "Internal toggle set both idle fields to 1800 then 120. Both deep fields survived."
        )

    def follow_timeout(self):
        # No pending traffic or retries. Stop before transport / hardware calls.
        u = self.cpu
        for deep in (0, 120, 1680, 65535):
            u.mem_write(0x255C0, bytes(0x100))
            self.set_fields(420, 120, deep, deep)
            assert self.step(5, 4, 418) == (419, (0, 0, 0))
            assert self.step(5, 4, 419) == (0, (0, 1, 0))
            self.call(0xE9CA)
            assert not self.reads and not self.writes
            assert u.mem_read(0x20001, 1) == b"\x05"
            assert u.mem_read(0x201BA, 1) == b"\x00"
            assert u.mem_read(0x201A0, 1) == b"\x01"
            assert u.mem_read(0x255C0, 4) == bytes.fromhex("44 02 45 47")
            self.call(0xA76, stop=BASE + 0xAAC)
            assert not self.reads and not self.writes
            assert u.mem_read(0x201A0, 1) == b"\x00"
        print(
            "State 4 -> 5 and internal packet 44 02 45 47 matched at all four deep values."
        )

    def step(self, mode, state, elapsed, ticks=10):
        u = self.cpu
        # Reset the state machine, counters and mutually exclusive output flags.
        u.mem_write(0x20000, bytes(0x220))
        u.mem_write(0x201BF, bytes([mode]))
        u.mem_write(0x20001, bytes([state]))
        u.mem_write(0x20168, pack("<I", ticks))
        counter = 0x20004 if mode <= 5 else 0x201EC
        u.mem_write(counter, pack("<I", elapsed))
        self.call(IDLE)
        assert self.reads == {(0x96A, 1, 1), (0x96C, 0, 1)}
        assert not self.writes
        flags = tuple(u.mem_read(addr, 1)[0] for addr in (0x2019F, 0x201BA, 0x201E8))
        return unpack("<I", u.mem_read(counter, 4))[0], flags


def exercise(code):
    b = Bench(code)
    b.toggle_idle()
    b.follow_timeout()
    # Change one field at a time and vary the deep words independently.
    # Evaluate the machine instructions at both sides of each boundary.
    controls = [
        (420, 65535, 65535),
        (420, 120, 120),
        (420, 0, 0),
        (420, 1680, 1680),
        (420, 65535, 120),
        (420, 120, 65535),
        (60, 65535, 65535),
        (65535, 65535, 65535),
    ]
    n = 0
    for first in (0, 120, 420, 65535):
        counts = sorted(
            {0, 8, 9, 14, 59, 119, 120, 418, 419, 420, 1679, 65533, 65534, 65535}
        )
        baseline = {}
        for other in controls:
            b.set_fields(first, *other)
            for case in product(range(7), range(10), counts):
                result = b.step(*case)
                assert result == baseline.setdefault(case, result), (first, other, case)
                n += 1
        print(f"First idle {first:5} | mode 5, state 4 |", end=" ")
        for before in (119, 419, 1679, 65534):
            print(f"{before + 1}: {baseline[5, 4, before][1][1]}", end="  ")
        print()
        for before in counts:
            fired = int(first != 0 and before + 1 >= first)
            for mode in range(6):
                assert baseline[mode, 4, before][1] == (0, fired, 0)
                for state in range(4):
                    assert baseline[mode, state, before][1] == (
                        int(before + 1 >= first),
                        0,
                        0,
                    )
                for state, fixed in ((7, 10), (8, 15)):
                    assert baseline[mode, state, before][1] == (
                        int(before + 1 >= fixed),
                        0,
                        0,
                    )
            assert baseline[6, 4, before][1] == (0, 0, fired)
    b.set_fields(420, 420, 65535, 65535)
    assert b.step(5, 4, 419, ticks=9) == (419, (0, 0, 0))
    assert b.request(0x92) == bytes.fromhex("a4 01 a4 01 ff ff ff ff 00 00 00 00")
    print(
        f"{n:,} timer executions matched. Counts are eligible steps, not measured seconds."
    )


def main():
    if not __debug__:
        raise RuntimeError("Use ordinary Python with assertions enabled")
    parts = images()
    code = parts["1610/rf.bin"]
    default = pack("<4H", 420, 1680, 420, 1680)
    assert [k for k, v in parts.items() if default in v] == ["1610/rf.bin"]
    assert (
        code.count(default) == 2
        and code[0x107DC:0x107E4] == code[0x17E28:0x17E30] == default
    )
    # Reset stub, application entry and jump table for 0x12.
    assert unpack("<I", code[0x20C:0x210])[0] == BASE + 0x2AD
    assert 0x995C + 2 * code[0x995D + 0x12] == 0x9B52
    accesses = immediate_accesses(code, TIMERS, TIMERS + 7)
    reads = [(pc, addr - TIMERS) for pc, op, addr in accesses if op.startswith("ldr")]
    assert sorted(
        (pc, offset) for pc, offset in reads if not 0x8F14 <= pc < 0x8F60
    ) == [(0x96A, 1), (0x96C, 0)]
    print(
        "Direct loads (file offset -> timer RAM byte):",
        " ".join(f"{pc:04x}->{v}" for pc, v in reads),
    )
    print(
        "Direct stores:",
        " ".join(f"{pc:04x}" for pc, op, _ in accesses if op.startswith("str")),
    )
    exercise(code)


if __name__ == "__main__":
    main()
