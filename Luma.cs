using System;
using System.IO;
using System.Linq;
using System.Collections.Generic;
using System.Collections.Concurrent;
using System.Threading;
using System.Threading.Tasks;
using System.Net;
using System.Net.Sockets;
using System.Text;
using System.Web.Script.Serialization;
using System.Runtime.InteropServices;
using System.Diagnostics;

class Luma {
    [StructLayout(LayoutKind.Sequential, CharSet=CharSet.Unicode)]
    struct Data {
        public uint flags, c1,c2,a1,a2,t1,t2,high,low,r1,r2;
        [MarshalAs(UnmanagedType.ByValTStr, SizeConst=260)] public string name;
        [MarshalAs(UnmanagedType.ByValTStr, SizeConst=14)] public string alt;
    }
    [DllImport("kernel32.dll",CharSet=CharSet.Unicode,SetLastError=true)]
    static extern IntPtr FindFirstFileEx(string path,int level,out Data d,int op,IntPtr filter,int flags);
    [DllImport("kernel32.dll",CharSet=CharSet.Unicode,SetLastError=true)]
    static extern bool FindNextFile(IntPtr handle,out Data d);
    [DllImport("kernel32.dll")] static extern bool FindClose(IntPtr handle);
    struct Entry {
        public string name;
        public long size, time;
        public ulong bits;
    }
    class Folder {
        public string path; public ulong bits;
        public volatile Entry[] files;
    }
    // A cheap prefilter. Collisions only cause an extra substring check.
    static ulong Mask(string s) {
        ulong bits=0;
        int prev=-1;
        foreach(char raw in s){
            int c=raw<128?(raw|32):char.ToLowerInvariant(raw);
            bits |= 1UL << (c&63);
            if(prev>=0)bits |= 1UL << ((prev*31+c*7)&63);
            prev=c;
        }
        return bits;
    }
    static ulong Triples(string s){
        uint h=0;
        ulong bits=0;
        for(int i=0;i<s.Length;i++){
            char c=s[i];
            h=((h<<8)|(byte)(c<128?(c|32):char.ToLowerInvariant(c)))&0xffffff;
            if(i>=2)bits|=1UL<<(int)((h*2654435761u)>>26);
        }
        return bits;
    }
    static volatile Folder[] snapshot;
    static ConcurrentDictionary<string,Folder> index = NewIndex();
    static ConcurrentDictionary<string,Folder> NewIndex(){
        return new ConcurrentDictionary<string,Folder>(StringComparer.OrdinalIgnoreCase);
    }
    static ConcurrentDictionary<string,byte> changed=new ConcurrentDictionary<string,byte>(StringComparer.OrdinalIgnoreCase);
    static List<FileSystemWatcher> watchers=new List<FileSystemWatcher>();
    static string[] roots;
    static int count, busy, skipped, overflow, version;
    static void Watch(string root){
        try {
            var w=new FileSystemWatcher(root);
            w.IncludeSubdirectories=true;
            w.InternalBufferSize=65536;
            w.NotifyFilter=NotifyFilters.FileName|NotifyFilters.DirectoryName|NotifyFilters.LastWrite|NotifyFilters.Size;
            w.Created+=Change; w.Changed+=Change; w.Deleted+=Change;
            w.Renamed+=(s,e)=>{Dirty(e.OldFullPath); Dirty(e.FullPath);};
            w.Error+=(s,e)=>Interlocked.Exchange(ref overflow,1);
            watchers.Add(w); w.EnableRaisingEvents=true;
        } catch {Interlocked.Exchange(ref overflow,1);}
    }
    static void Change(object sender,FileSystemEventArgs e){Dirty(e.FullPath);}
    static void Dirty(string path){
        var dir=Path.GetDirectoryName(path);
        if(dir!=null) changed[dir.TrimEnd('\\')+"\\"]=0;
    }
    static void Scan(string root,bool update){
        var todo=new Stack<string>(); todo.Push(root);
        var list=new List<Entry>();
        while(todo.Count>0){
            string path=todo.Pop();
            Folder old; index.TryGetValue(path,out old);
            list.Clear();
            Data d;
            var h=FindFirstFileEx(@"\\?\"+path+"*",1,out d,0,IntPtr.Zero,2);
            if(h.ToInt64()==-1){
                if(Marshal.GetLastWin32Error()!=2)Interlocked.Increment(ref skipped);
                if(old==null)continue;
            } else try {
                do {
                    if(d.name=="."||d.name=="..")continue;
                    bool dir=(d.flags&16)!=0;
                    if(dir && (d.flags&1024)==0){
                        string sub=path+d.name+"\\";
                        if(!update||!index.ContainsKey(sub))todo.Push(sub);
                    }
                    list.Add(new Entry{name=d.name,size=dir?-1:((long)d.high<<32)+d.low,
                        time=(((long)d.t2<<32)+d.t1)/10000-11644473600000L,bits=Mask(d.name)});
                } while(FindNextFile(h,out d));
                if(Marshal.GetLastWin32Error()!=18)Interlocked.Increment(ref skipped);
            } finally {FindClose(h);}
            if(old!=null){
                var dirs=new HashSet<string>(list.Where(x=>x.size<0).Select(x=>x.name),StringComparer.Ordinal);
                foreach(var e in old.files)if(e.size<0&&!dirs.Contains(e.name)){
                    string prefix=path+e.name+"\\";
                    foreach(var key in index.Keys)if(key.StartsWith(prefix,StringComparison.OrdinalIgnoreCase)){
                        Folder gone;
                        if(index.TryRemove(key,out gone)){snapshot=null;Interlocked.Add(ref count,-gone.files.Length);}
                    }
                }
            }
            if(old==null){
                index[path]=new Folder{path=path,bits=Triples(path),files=list.ToArray()};
                if(update)snapshot=null;
            }
            Interlocked.Add(ref count,list.Count-(old==null?0:old.files.Length));
            if(old!=null)old.files=list.ToArray();
        }
    }
    static void Refresh(){
        if(Interlocked.CompareExchange(ref busy,1,0)!=0)return;
        Task.Run(()=>{
            try {
                snapshot=null; index=NewIndex(); count=skipped=overflow=0;
                Parallel.ForEach(roots,new ParallelOptions{MaxDegreeOfParallelism=2},r=>Scan(r,false));
            } finally {snapshot=index.Values.ToArray();Interlocked.Increment(ref version);busy=0;}
        });
    }
    static void Updates(){
        while(true){
            Thread.Sleep(1200);
            if(changed.IsEmpty||Interlocked.CompareExchange(ref busy,2,0)!=0)continue;
            try{
                bool dirty=false; foreach(string path in changed.Keys){
                    byte b;
                    if(changed.TryRemove(path,out b)&&index.ContainsKey(path)){
                        Scan(path,true);dirty=true;
                    }
                }
                if(dirty){if(snapshot==null)snapshot=index.Values.ToArray();Interlocked.Increment(ref version);}
            }finally{busy=0;}
        }
    }
    public class Query {
        public string q="", ext="", drive="", sort="", action="", path="";
        public long since=0, min=0, until=0;
        public int limit=0;
    }
    struct Hit {
        public Entry e; public string dir; public long score; public int id;
    }
    class Order:IComparer<Hit>{
        public int Compare(Hit a,Hit b){
            int n=a.score.CompareTo(b.score);
            return n!=0?n:b.id.CompareTo(a.id);
        }
    }
    static object Status(){
        return new {count,scanning=busy==1,version,skipped,overflow,roots};
    }
    static int Find(string name,string term,bool ascii){
        if(!ascii){
            if(term[0]>=128 && char.ToUpperInvariant(term[0])==term[0] && name.IndexOf(term[0])<0)return -1;
            return name.IndexOf(term,StringComparison.OrdinalIgnoreCase);
        }
        char first=term[0];
        for(int i=0;i<=name.Length-term.Length;i++){
            char c=name[i];
            if(c!=first && !(c>='A'&&c<='Z'&&c+32==first))continue;
            int j=1;
            for(;j<term.Length;j++){
                c=name[i+j];
                if(c!=term[j] && !(c>='A'&&c<='Z'&&c+32==term[j]))break;
            }
            if(j==term.Length)return i;
        }
        return -1;
    }
    static object Search(Query q){
        var sw=Stopwatch.StartNew();
        var terms=q.q.Trim().Split(new[]{' '},StringSplitOptions.RemoveEmptyEntries);
        var bits=terms.Select(Mask).ToArray();
        var triples=terms.Select(Triples).ToArray();
        bool[] ascii=terms.Select(t=>t.All(c=>c<128)).ToArray();
        var lower=terms.Select(t=>t.ToLowerInvariant()).ToArray();
        var exts=new HashSet<string>(q.ext.Split(','),StringComparer.OrdinalIgnoreCase);
        var best=new SortedSet<Hit>(new Order());
        int limit=Math.Min(2000,Math.Max(100,q.limit)),total=0;
        long threshold=long.MinValue;
        var needed=new bool[terms.Length];
        var folders=snapshot??index.Select(p=>p.Value).ToArray();
        foreach(var f in folders){

            if(q.drive!=""&&!f.path.StartsWith(q.drive,StringComparison.OrdinalIgnoreCase))continue;
            ulong mask=0;
            for(int i=0;i<terms.Length;i++){
                needed[i]=(triples[i]&f.bits)!=triples[i]||Find(f.path,lower[i],ascii[i])<0;
                if(needed[i])mask|=bits[i];
            }
            foreach(var e in f.files){
                if((mask&e.bits)!=mask||e.time<q.since||(q.until>0&&e.time>=q.until)||(q.min>0&&e.size<q.min))continue;
                if(q.ext=="folder"){if(e.size>=0)continue;}
                else if(q.ext!=""){
                    int j=e.name.LastIndexOf('.');
                    if(e.size<0||j<0||!exts.Contains(e.name.Substring(j+1)))continue;
                }
                int rank=0;
                for(int i=0;i<terms.Length;i++){
                    if((bits[i]&e.bits)!=bits[i])continue;
                    int pos=Find(e.name,lower[i],ascii[i]);
                    if(pos<0&&needed[i]){rank=-1;break;}
                    if(pos>=0)rank+=pos==0?(terms[i].Length==e.name.Length?5:3):1;
                }
                if(rank<0)continue;
                total++;
                long score=q.sort=="size"?e.size:q.sort=="date"?e.time:e.time+rank*100000000000000L;
                if(score<=threshold)continue;
                best.Add(new Hit{e=e,dir=f.path,score=score,id=total});
                if(best.Count>limit)best.Remove(best.Min);
                if(best.Count==limit)threshold=best.Min.score;
            }
        }
        var rows=best.Reverse().Select(h=>new {name=h.e.name,dir=h.dir,size=h.e.size,time=h.e.time}).ToArray();
        return new {rows,total,ms=Math.Round(sw.Elapsed.TotalMilliseconds,1),status=Status()};
    }
    static string host,html,token=Guid.NewGuid().ToString("N");

    static void Serve(TcpClient client){
        using(client)try{
            client.ReceiveTimeout=4000;client.SendTimeout=5000;
            var stream=client.GetStream();
            var reader=new StreamReader(stream,Encoding.ASCII,false,4096,true);
            string line=reader.ReadLine(),header;
            var headers=new Dictionary<string,string>(StringComparer.OrdinalIgnoreCase);
            while(!string.IsNullOrEmpty(header=reader.ReadLine())){
                int p=header.IndexOf(':');
                if(p<1||headers.Count>50||header.Length>8192)return;
                headers[header.Substring(0,p)]=header.Substring(p+1).Trim();
            }
            if(headers["Host"]!=host)return;
            string type="application/json",body;
            if(line=="GET / HTTP/1.1"){
                type="text/html";body=html;
            }else{
                if(line!="POST /query HTTP/1.1"||headers["Origin"]!="http://"+host||headers["X-Luma"]!=token)return;
                int length=int.Parse(headers["Content-Length"]);
                if(length<1||length>16384)return;
                var chars=new char[length];
                if(reader.ReadBlock(chars,0,length)!=length)return;
                var json=new JavaScriptSerializer{MaxJsonLength=16000000};
                var q=json.Deserialize<Query>(Uri.UnescapeDataString(new string(chars)));
                if(q.action=="status")body=json.Serialize(Status());
                else if(q.action=="refresh"){Refresh();body="{}";}
                else if(q.action=="reveal"){
                    Folder f;
                    string dir=Path.GetDirectoryName(q.path).TrimEnd('\\')+"\\";
                    if(!index.TryGetValue(dir,out f)||!f.files.Any(e=>dir+e.name==q.path)||q.path.Contains("\""))return;
                    Process.Start(new ProcessStartInfo(Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.Windows),"explorer.exe"),"/select,\""+q.path+"\""){UseShellExecute=false});
                    body="{}";
                }else{
                    if(q.q.Length>256||q.ext.Length>512)return;
                    lock(watchers){body=json.Serialize(Search(q));}
                }
            }
            byte[] data=Encoding.UTF8.GetBytes(body);
            byte[] start=Encoding.ASCII.GetBytes("HTTP/1.1 200 OK\r\nContent-Type: "+type+"; charset=utf-8\r\nContent-Length: "+data.Length+"\r\nCache-Control: no-store\r\nX-Frame-Options: DENY\r\nContent-Security-Policy: default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; img-src data:; frame-ancestors 'none'; base-uri 'none'\r\nConnection: close\r\n\r\n");
            stream.Write(start,0,start.Length);stream.Write(data,0,data.Length);
        }catch(Exception){}
    }
    static void Main(string[] args){
        roots=args.Length>0?args.Select(x=>Path.GetFullPath(x).TrimEnd('\\')+"\\").ToArray():
            DriveInfo.GetDrives().Where(d=>d.DriveType==DriveType.Fixed&&d.IsReady).Select(d=>d.Name).ToArray();
        using(var reader=new StreamReader(typeof(Luma).Assembly.GetManifestResourceStream("index.html")))
            html=reader.ReadToEnd().Replace("__TOKEN__",token);
        var server=new TcpListener(IPAddress.Loopback,0);server.Start();
        host=server.LocalEndpoint.ToString();
        Console.WriteLine("Luma   http://"+host+"/");
        Console.WriteLine("Keep this window open. Press Ctrl+C to quit.");
        foreach(string root in roots)Watch(root);
        Refresh();
        new Thread(Updates){IsBackground=true}.Start();
        if(Environment.GetEnvironmentVariable("LUMA_NO_BROWSER")!="1")
            try{Process.Start("http://"+host+"/");}catch{}
        while(true){
            var c=server.AcceptTcpClient();
            ThreadPool.QueueUserWorkItem(_=>Serve(c));
        }
    }
}
