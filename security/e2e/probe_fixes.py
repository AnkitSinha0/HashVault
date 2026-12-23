import requests,hashlib,uuid,os,subprocess,sys
B="http://127.0.0.1:28080/api/v1"; bad=0
def ck(n,ok,i=""):
    global bad; bad+=not ok; print("PASS" if ok else "FAIL",n,i)
em=f"{uuid.uuid4().hex}@example.com"
r=requests.post(B+"/auth/register",json=dict(name="Probe",email=em,password="correct-horse-9")).json()["data"]
h={"Authorization":"Bearer "+r["access_token"]}
mk=lambda p=None: requests.post(B+"/folders",json=dict(name="d",parent_folder_id=p),headers=h).json()["data"]["id"]
top=mk(); sub=mk(top); d=os.urandom(3000)
m=dict(file_name="f",mime_type="a/b",size=3000,checksum=hashlib.sha256(d).hexdigest(),folder_id=sub)
i=requests.post(B+"/files/init-upload",json=m,headers=h).json()["data"]
requests.put(i["upload_url"],data=d,headers=i["upload_headers"]).raise_for_status()
f=requests.post(B+"/files/confirm",json=m,headers=h).json()["data"]["id"]
url=requests.get(f"{B}/files/{f}/download",headers=h).json()["data"]["download_url"]
ck("file readable before",requests.get(url).content==d)
ck("A18 delete folder",requests.delete(f"{B}/folders/{top}",headers=h).status_code==204)
ck("A18 nested file gone",requests.get(f"{B}/files/{f}/download",headers=h).status_code==404)
ck("A18 old URL has no bytes",requests.get(url).status_code==404)
ck("A18 subfolder gone",requests.get(f"{B}/folders/{sub}",headers=h).status_code==404)
l=requests.post(B+"/auth/login",json=dict(email=em,password="correct-horse-9")).json()["data"]
ck("A18 quota refunded",l["user"]["used_storage"]==0)
g=requests.get(B+"/auth/google"); st=g.json()["state"]; print("     cookie:",g.headers["Set-Cookie"].replace(st,"<state>"))
ck("A13 callback without cookie",requests.get(B+"/auth/google/callback",params=dict(code="c",state=st)).status_code==401)
t=l["refresh_token"]
a=[requests.post(B+"/auth/refresh",json=dict(refresh_token=t)).status_code for _ in range(2)]; ck("A9 replay refused",a==[200,401],a)
t=requests.post(B+"/auth/login",json=dict(email=em,password="correct-horse-9")).json()["data"]["refresh_token"]
subprocess.run(["docker","stop","-t","1","hvfix-redis-1"],check=True,capture_output=True)
o=requests.post(B+"/auth/logout",json=dict(refresh_token=t)); ck("A19 logout during outage",o.status_code==503,o.text)
subprocess.run(["docker","start","hvfix-redis-1"],check=True,capture_output=True)
for _ in range(100):
    o=requests.post(B+"/auth/logout",json=dict(refresh_token=t))
    if o.status_code==200: break
ck("A19 logout after recovery",o.status_code==200)
ck("A19 token is dead",requests.post(B+"/auth/refresh",json=dict(refresh_token=t)).status_code==401)
sys.exit(bad>0)
