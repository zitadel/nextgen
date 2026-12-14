"""Split constant Wasm data from precompiled code. check.mjs verifies the result."""
import gzip
import json
from pathlib import Path
import sys


def read(data, pos):
    """Read a non-negative 32-bit LEB128 value from a section."""
    value = 0
    for shift in range(0, 35, 7):
        octet = data[pos]
        pos += 1
        value |= (octet & 127) << shift
        if not octet & 128:
            return value, pos
    raise ValueError("unterminated integer")


def sections(data):
    if data[:8] != b"\0asm\x01\0\0\0":
        raise ValueError("expected a Wasm v1 module")
    pos = 8
    while pos < len(data):
        start = pos
        kind = data[pos]
        size, pos = read(data, pos + 1)
        end = pos + size
        if end > len(data):
            raise ValueError("truncated section")
        yield kind, data[pos:end], data[start:end]
        pos = end


def split(wasm):
    code = bytearray(wasm[:8])
    memory = count = end = None
    for kind, data, section in sections(wasm):
        if kind == 8:
            raise ValueError("start function would run before data restoration")
        if kind == 5:  # memory
            num, i = read(data, 0)
            flags, i = read(data, i)
            pages, i = read(data, i)
            if num != 1 or flags not in (0, 1) or not 0 < pages <= 2048:
                raise ValueError("unsupported linear memory layout")
            memory = bytearray(pages * 65536)
        if kind == 12:  # data count
            count, _ = read(data, 0)
            continue
        if kind != 11:  # preserve every section except data and data count
            code += section
            continue
        segments, i = read(data, 0)
        if count not in (None, segments) or memory is None:
            raise ValueError("unexpected data or memory layout")
        end = 0
        for _ in range(segments):
            flag, i = read(data, i)
            if flag != 0 or data[i] != 0x41:
                raise ValueError("only active i32.const segments are supported")
            addr, i = read(data, i + 1)
            if data[i] != 0x0B:
                raise ValueError("unexpected offset expression")
            length, i = read(data, i + 1)
            if i + length > len(data) or addr + length > len(memory):
                raise ValueError("out-of-bounds data segment")
            memory[addr:addr + length] = data[i:i + length]
            end = max(end, addr + length)
            i += length
        if i != len(data):
            raise ValueError("extra data after last segment")
    if memory is None or end is None:
        raise ValueError("missing memory or data")
    return code, memory[:end], len(memory)


code, image, initial = split(Path(sys.argv[1]).read_bytes())
packed = gzip.compress(image, compresslevel=6, mtime=0)
out = Path(sys.argv[2])
(out / "app.wasm").write_bytes(code)
(out / "image.bin").write_bytes(packed)
print(json.dumps(dict(wasm=len(code), compressedData=len(packed), initialMemory=initial)))
