import requests, hashlib, uuid, os, sys
port=sys.argv[1]; B=f"http://127.0.0.1:{port}/api/v1"
def user():
    r=requests.post(B+"/auth/register",json=dict(name="Probe",email=f"{uuid.uuid4().hex}@example.com",password="correct-horse-9")); assert r.status_code==201,r.text
    return {"Authorization":"Bearer "+r.json()["data"]["access_token"]}
stolen=0
for variant in ("junk-body","junk-body+alg","empty-body-declared-length"):
    a,b=user(),user(); d=os.urandom(5000); hx=hashlib.sha256(d).hexdigest()
    m=dict(file_name="x",mime_type="a/b",size=len(d),checksum=hx)
    i=requests.post(B+"/files/init-upload",json=m,headers=a).json()["data"]
    requests.put(i["upload_url"],data=d,headers=i["upload_headers"]).raise_for_status()
    assert requests.post(B+"/files/confirm",json=m,headers=a).status_code==201
    i=requests.post(B+"/files/init-upload",json=m,headers=b).json()["data"]
    h={"x-amz-copy-source":f"/hashvault/objects/{hx}"}
    if "alg" in variant: h["x-amz-checksum-algorithm"]="SHA256"
    body=os.urandom(5000)
    if variant.startswith("empty"):
        h["Content-Length"]="5000"; h["x-amz-checksum-algorithm"]="SHA256"
        s=requests.Session(); q=s.prepare_request(requests.Request("PUT",i["upload_url"],data=b"",headers=h)); q.headers["Content-Length"]="5000"
        try: r=s.send(q,timeout=4)
        except requests.RequestException as e: print(port,variant,"request error",type(e).__name__); r=None
    else: r=requests.put(i["upload_url"],data=body,headers=h)
    c=requests.post(B+"/files/confirm",json=m,headers=b); got=False
    if c.status_code==201:
        u=requests.get(f"{B}/files/{c.json()['data']['id']}/download",headers=b).json()["data"]["download_url"]
        got=requests.get(u).content==d
    stolen+=got
    code=r.text.split("<Code>")[1].split("<")[0] if r is not None and "<Code>" in r.text else ""
    print(port,variant,"put=",r.status_code if r is not None else None,code,"confirm=",c.status_code,"STOLEN" if got else "blocked")
print(port,"stolen:",stolen)
