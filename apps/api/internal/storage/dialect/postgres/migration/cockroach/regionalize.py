#!/usr/bin/env python3
"""CockroachDB POC: builds a multi-region setup script from baseline.sql and regional.sql.

Usage: regionalize.py <this dir> <out.sql>, then run out.sql on a database
that already has its regions. Tables are created with their locality inside
one transaction (primary keys inlined, since a REGIONAL BY ROW table cannot
gain a primary key later), user-data tables get a visible home_region column
(a trigger cannot write the hidden crdb_region), and the policy trigger
follows the commit. Goose versions still have to be recorded afterwards.
"""
import re,sys
def inline_pks(b):
    pks=dict()
    def grab(m):
        pks[m.group(1)]=m.group(2); return ''
    b=re.sub(r'ALTER TABLE ONLY zitadel_nextgen\.(\w+)\n    ADD (CONSTRAINT \w+ PRIMARY KEY \([^)]*\));\n',grab,b)
    def put(m):
        t=m.group(1)
        if t not in pks: return m.group(0)
        return f'CREATE TABLE zitadel_nextgen.{t} ({m.group(2)},\n    {pks[t]}\n);'
    b=re.sub(r'CREATE TABLE zitadel_nextgen\.(\w+) \((.*?)\n\);',put,b,flags=re.S)
    return b,len(pks)
def add_locality(b,r):
    rbr=set(re.findall(r'ALTER TABLE zitadel_nextgen\.(\w+) SET LOCALITY REGIONAL BY ROW',r))
    glob=set(re.findall(r'ALTER TABLE zitadel_nextgen\.(\w+) SET LOCALITY GLOBAL',r))
    def loc(m):
        t=m.group(1)
        body=m.group(2)
        if t in rbr:
            body+=",\n    home_region public.crdb_internal_region NOT NULL DEFAULT default_to_database_primary_region(gateway_region())::public.crdb_internal_region"
            l=' LOCALITY REGIONAL BY ROW AS home_region'
        else:
            l=' LOCALITY GLOBAL' if t in glob else ''
        return f'CREATE TABLE zitadel_nextgen.{t} ({body}\n){l};'
    return re.sub(r'CREATE TABLE zitadel_nextgen\.(\w+) \((.*?)\n\);',loc,b,flags=re.S)
def split(s):
    out=[];buf=[];ind=False
    for l in s.split('\n'):
        if not ind and l.startswith('--'): continue
        buf.append(l)
        if l.count('$$')%2==1: ind=not ind
        if not ind and l.rstrip().endswith(';'):
            t='\n'.join(buf).strip(); buf=[]
            if t: out.append(t)
    return out
D=sys.argv[1]
b=open(D+'/baseline.sql').read(); r=open(D+'/regional.sql').read()
b,n=inline_pks(b); b=add_locality(b,r); r=r.replace('NEW.crdb_region','NEW.home_region')
bs=split(b); rs=[s for s in split(r) if 'SET LOCALITY' not in s and 'schema_locked' not in s]
body=[s for s in bs if not s.startswith('CREATE TRIGGER')]+[s for s in rs if not s.startswith(('CREATE TRIGGER','CREATE OR REPLACE FUNCTION'))]
post=[s for s in rs if s.startswith('CREATE OR REPLACE FUNCTION')]+[s for s in bs+rs if s.startswith('CREATE TRIGGER')]
open(sys.argv[2],'w').write('SET autocommit_before_ddl = false;\nBEGIN;\n'+'\n'.join(body)+'\nCOMMIT;\n'+'\n'.join(post)+'\n')
print(n,'pks inlined',len(body),len(post))
