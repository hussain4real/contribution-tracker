from collections import Counter
import datetime as dt, json, pathlib, sys
def stamp(s):
    return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
f=pathlib.Path(sys.argv[1])
actions=json.loads(f.read_text())
rows=[]
cost=Counter()
wall=Counter()
for a in actions:
    if not (a.get("TimeStart","").startswith("20") and a.get("TimeDone","").startswith("20")):
        continue
    s=stamp(a["TimeStart"])
    e=stamp(a["TimeDone"])
    cpu=(a.get("CmdUser",0)+a.get("CmdSys",0))/1e9
    rows.append((a['Mode'], a.get('Package',''), s,e,cpu))
    cost[a['Mode']]+=cpu
    wall[a['Mode']]+=e-s
base=min(r[2] for r in rows)
for mode in dict(wall.most_common(12)):
    group=[r for r in rows if r[0]==mode]
    print("%-22s %4d actions start %6.1f end %6.1f cumulative %7.1fs CPU %7.1fs"%(mode,len(group),min(r[2] for r in group)-base,max(r[3] for r in group)-base,wall[mode],cost[mode]))
print('Most expensive individual builds')
for m,p,s,e,c in sorted([r for r in rows if r[0]=='build'],key=lambda r:r[2]-r[3])[:16]:
    print(" %-52s start %6.1f end %6.1f total %6.1fs CPU %6.1fs"%(p[:52],s-base,e-base,e-s,c))
