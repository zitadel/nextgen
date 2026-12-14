"""Move constant active data into a local gzip asset. Never recompile Wasm at runtime."""
import gzip,json,sys
from pathlib import Path

def read(b,i):
 v=0; sh=0
 while True:
  c=b[i];i+=1;v|=(c&127)<<sh
  if not c&128:return v,i
  sh+=7
def sections(b):
 assert b[:8]==b'\x00asm\x01\0\0\0'
 i=8
 while i<len(b):
  j=i;t=b[i];n,i=read(b,i+1)
  yield t,b[i:i+n],b[j:i+n]
  i+=n


def split(wasm):
    code=bytearray(wasm[:8])
    memory=None
    count=None
    for t,b,section in sections(wasm):
        if t==8: raise ValueError("module must not run a start function")
        if t==5:
            num,i=read(b,0)
            flags,i=read(b,i)
            pages,i=read(b,i)
            assert num==1 and flags in (0,1) and 0<pages<=2048
            memory=bytearray(pages*65536)
        if t==12:
            count,_=read(b,0)
            continue
        if t!=11:
            code+=section
            continue
        n,i=read(b,0)
        assert count in (None,n) and memory is not None
        end=0
        for _ in range(n):
            flag,i=read(b,i)
            assert flag==0 and b[i]==0x41
            addr,i=read(b,i+1)
            assert b[i]==11
            length,i=read(b,i+1)
            assert i+length<=len(b) and addr+length<=len(memory)
            memory[addr:addr+length]=b[i:i+length]
            end=max(end,addr+length)
            i+=length
        assert i==len(b)
    return code, memory[:end],len(memory)


code,image,initial=split(Path(sys.argv[1]).read_bytes())
packed=gzip.compress(image,compresslevel=6,mtime=0)
p=Path(sys.argv[2])
(p/'app.wasm').write_bytes(code)
(p/'image.bin').write_bytes(packed)
print(json.dumps(dict(wasm=len(code), compressedData=len(packed),initialMemory=initial)))