import requests, hashlib, uuid, os, sys
B="http://127.0.0.1:28080/api/v1"; bad=0
def ck(n,ok,info=""):
    global bad; bad+=not ok; print("PASS" if ok else "FAIL",n,info)
def user():
    r=requests.post(B+"/auth/register",json=dict(name="Probe",email=f"{uuid.uuid4().hex}@example.com",password="correct-horse-9"))
    assert r.status_code==201,r.text
    return {"Authorization":"Bearer "+r.json()["data"]["access_token"]}
def up(h,data,body=None,extra=None):
    m=dict(file_name="f.bin",mime_type="application/octet-stream",size=len(data),checksum=hashlib.sha256(data).hexdigest())
    i=requests.post(B+"/files/init-upload",json=m,headers=h).json()["data"]; p=None
    if not i["deduplicated"]:
        p=requests.put(i["upload_url"],data=data if body is None else body,headers={**i["upload_headers"],**(extra or {})})
    return p,requests.post(B+"/files/confirm",json=m,headers=h)
a,b=user(),user(); d=os.urandom(5000); hx=hashlib.sha256(d).hexdigest()
p,c=up(a,d); ck("A upload+confirm",c.status_code in(200,201),f"{p.status_code} {c.status_code}")
fid=c.json()["data"]["id"]
dl=lambda h: requests.get(f"{B}/files/{fid}/download",headers=h)
ck("A download matches",requests.get(dl(a).json()["data"]["download_url"]).content==d)
ck("B cannot open A file",dl(b).status_code==404)
m=dict(file_name="x",mime_type="a/b",size=len(d),checksum=hx)
ck("B confirm by hash only refused",requests.post(B+"/files/confirm",json=m,headers=b).status_code==422)
url=requests.post(B+"/files/init-upload",json=m,headers=b).json()["data"]
for src in (f"/hashvault/objects/{hx}",f"hashvault/objects/{hx}"):
    r=requests.put(url["upload_url"],data=b"",headers={**url["upload_headers"],"x-amz-copy-source":src})
    c=requests.post(B+"/files/confirm",json=m,headers=b)
    ck("A33 copy-source refused",r.status_code>=400 and c.status_code==422,f"put={r.status_code} confirm={c.status_code}")
p,c=up(b,d); ck("B real upload dedups",c.status_code in(200,201),c.status_code)
ck("A delete",requests.delete(f"{B}/files/{fid}",headers=a).status_code in(200,204))
bid=c.json()["data"]["id"]
u=requests.get(f"{B}/files/{bid}/download",headers=b).json()["data"]["download_url"]
ck("B copy survives A delete",requests.get(u).content==d)
sys.exit(bad>0)
