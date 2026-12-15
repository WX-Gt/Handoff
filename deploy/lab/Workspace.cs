using System;
using System.Diagnostics;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.IO;
using System.Runtime.InteropServices;
using System.Security.Cryptography;
using System.Text;
using System.Text.RegularExpressions;
using System.Threading;
using System.Threading.Tasks;
using System.Windows.Forms;
using Microsoft.Web.WebView2.Core;
using Microsoft.Web.WebView2.WinForms;

[assembly:System.Reflection.AssemblyProduct("Handoff")]
[assembly:System.Reflection.AssemblyTitle("Handoff")]
[assembly:System.Reflection.AssemblyDescription("Handoff")]
namespace Workspace {
    internal sealed class WorkspaceWindow : Form {
        const string Origin = "http://127.0.0.1:8771";
        static readonly string Home = AppDomain.CurrentDomain.BaseDirectory;
        static readonly Color Canvas = Color.FromArgb(248,245,239);
        static readonly Color Ink = Color.FromArgb(51,38,31);
        static readonly Color Clay = Color.FromArgb(182,78,32);
        readonly Welcome welcome = new Welcome();
        readonly WebView2 web = new WebView2();
        bool booting;
        Task initialized;
        TaskCompletionSource<bool> firstFrame;

        [DllImport("dwmapi.dll")]
        static extern int DwmSetWindowAttribute(IntPtr hwnd, int attr, ref int value, int size);
        [DllImport("user32.dll")]
        static extern bool SetProcessDpiAwarenessContext(IntPtr context);
        [DllImport("user32.dll")]
        static extern bool SetForegroundWindow(IntPtr hwnd);
        [DllImport("user32.dll")]
        static extern bool IsIconic(IntPtr hwnd);
        [DllImport("user32.dll")]
        static extern bool ShowWindow(IntPtr hwnd, int cmd);
        [DllImport("shell32.dll", CharSet=CharSet.Unicode)]
        static extern int SetCurrentProcessExplicitAppUserModelID(string appID);
        [STAThread]
        static void Main() {
            SetProcessDpiAwarenessContext(new IntPtr(-4));
            SetCurrentProcessExplicitAppUserModelID("Workspace.Desktop");
            bool first;
            using(var mutex = new Mutex(true, @"Local\Workspace.Desktop.Shell",out first)){
                if(!first){
                    foreach(var p in Process.GetProcessesByName("Workspace.Desktop")){
                        if(p.Id==Process.GetCurrentProcess().Id || p.MainWindowTitle!="Handoff")continue;
                        if(IsIconic(p.MainWindowHandle))ShowWindow(p.MainWindowHandle,9);
                        SetForegroundWindow(p.MainWindowHandle);
                        break;
                    }
                    return;
                }
                Application.EnableVisualStyles();
                Application.SetCompatibleTextRenderingDefault(false);
                Application.Run(new WorkspaceWindow());
            }
        }

        WorkspaceWindow() {
            Text = "Handoff";
            Icon = Icon.ExtractAssociatedIcon(Application.ExecutablePath);
            BackColor = Canvas;
            StartPosition = FormStartPosition.CenterScreen;
            AutoScaleMode = AutoScaleMode.Dpi;
            AutoScaleDimensions = new SizeF(96,96);
            var area = Screen.FromPoint(Cursor.Position).WorkingArea;
            float scale;
            using(var g=Graphics.FromHwnd(IntPtr.Zero))scale=g.DpiX/96f;
            Size = new Size(Math.Min((int)(1440*scale), (int)(area.Width*.93)),Math.Min((int)(960*scale),(int)(area.Height*.94)));
            MinimumSize = new Size(Math.Min((int)(860*scale),area.Width),Math.Min((int)(580*scale),area.Height));
            web.Dock = welcome.Dock = DockStyle.Fill;
            web.DefaultBackgroundColor = Canvas;
            Controls.Add(web);
            Controls.Add(welcome);
            welcome.BringToFront();
            Shown += delegate { Start(); };
            welcome.Again += delegate { Start(); };
        }
        void Caption() {
            if(SystemInformation.HighContrast)return;
            int background=ColorTranslator.ToWin32(Canvas),text=ColorTranslator.ToWin32(Ink);
            int border=ColorTranslator.ToWin32(Color.FromArgb(219,206,192)),light=0;
            DwmSetWindowAttribute(Handle,20,ref light,4);
            DwmSetWindowAttribute(Handle,35,ref background,4);
            DwmSetWindowAttribute(Handle,36,ref text,4);
            DwmSetWindowAttribute(Handle,34,ref border,4);
        }
        protected override void OnHandleCreated(EventArgs e){base.OnHandleCreated(e);Caption();}
        protected override void WndProc(ref Message m){
            base.WndProc(ref m);
            if((m.Msg==0x031A || m.Msg==0x320 || m.Msg==0x1A) && IsHandleCreated)Caption();
        }
        static bool Local(string address){
            Uri uri;
            return Uri.TryCreate(address,UriKind.Absolute,out uri) && uri.GetLeftPart(UriPartial.Authority)==Origin;
        }
        static void OpenExternal(string link) {
            Uri uri;
            if(Uri.TryCreate(link,UriKind.Absolute,out uri) && (uri.Scheme=="https" || uri.Scheme=="http"))
                try{Process.Start(new ProcessStartInfo(uri.AbsoluteUri){UseShellExecute=true});} catch(System.ComponentModel.Win32Exception){}
        }
        async Task InitializeBrowser() {
            var profile=Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"Workspace","Desktop");
            var env=await CoreWebView2Environment.CreateAsync(null,profile);
            if(IsDisposed)return;
            await web.EnsureCoreWebView2Async(env);
            var core=web.CoreWebView2;
            core.Settings.IsStatusBarEnabled=false;
            core.Settings.IsPasswordAutosaveEnabled=false;
            core.Settings.IsGeneralAutofillEnabled=false;
            core.Settings.IsBuiltInErrorPageEnabled=false;
            core.NewWindowRequested+=(sender,e)=>{
                e.Handled=true;
                if(e.IsUserInitiated)OpenExternal(e.Uri);
            };
            core.NavigationStarting+=(sender,e)=>{
                if(!Local(e.Uri)){
                    e.Cancel=true;
                    if(e.IsUserInitiated)OpenExternal(e.Uri);
                }
            };
            core.WebMessageReceived+=(sender,e)=>{
                if(!Local(e.Source))return;
                if(firstFrame==null)return;
                if(e.WebMessageAsJson=="\"workbench-ready\"")firstFrame.TrySetResult(true);
                if(e.WebMessageAsJson=="\"workbench-error\"")firstFrame.TrySetResult(false);
            };
            core.NavigationCompleted+=(sender,e)=>{
                if(!e.IsSuccess && firstFrame!=null)firstFrame.TrySetResult(false);
            };
        }

        // Keep the account password in Connect.ps1. Only the same Windows user can
        // recover the encrypted session received through this process's pipe.
        static string SignIn(){
            var ps=Path.Combine(Environment.SystemDirectory,@"WindowsPowerShell\v1.0\powershell.exe");
            var config=new ProcessStartInfo(ps,"-NoLogo -NoProfile -NonInteractive -ExecutionPolicy RemoteSigned -File \""+
                Path.Combine(Home,"Connect.ps1")+"\" -Desktop"){
                WorkingDirectory=Home,UseShellExecute=false,CreateNoWindow=true,RedirectStandardOutput=true,RedirectStandardError=true
            };
            using(var proc=Process.Start(config)){
                // The launcher writes one DPAPI-protected line. A proxy started on a
                // cold boot may retain handles, so waiting for pipe EOF can hang.
                var output=proc.StandardOutput.ReadLineAsync();
                var errors=proc.StandardError.ReadToEndAsync();
                if(!proc.WaitForExit(35000)){proc.Kill();throw new TimeoutException();}
                if(proc.ExitCode!=0 || !output.Wait(1200) || String.IsNullOrEmpty(output.Result))throw new InvalidOperationException("Sign in");
                var bytes=Convert.FromBase64String(output.Result.Trim());
                var clear=ProtectedData.Unprotect(bytes,null,DataProtectionScope.CurrentUser);
                var value=Encoding.Unicode.GetString(clear);
                Array.Clear(clear,0,clear.Length);
                if(!Regex.IsMatch(value,@"\A[a-f0-9]{64}\z"))throw new InvalidDataException();
                return value;
            }
        }
        async void Start(){
            if(booting)return;
            booting=true;
            welcome.Begin();
            var phase="configuration";
            var elapsed=Stopwatch.StartNew();
            try {
                phase="sign-in";
                var signIn=Task.Run((Func<string>)SignIn);
                if(initialized==null || initialized.IsFaulted)initialized=InitializeBrowser();
                var all=Task.WhenAll(initialized, signIn);
                if(await Task.WhenAny(all,Task.Delay(37000))!=all)throw new TimeoutException();
                await all;
                if(IsDisposed)return;
                phase="session";
                welcome.Status="正在读取项目";
                var cookies=web.CoreWebView2.CookieManager;
                var cookie=cookies.CreateCookie("handoff_cluster",signIn.Result,"127.0.0.1","/");
                cookie.IsHttpOnly=true;
                cookie.SameSite=CoreWebView2CookieSameSiteKind.Strict;
                cookies.AddOrUpdateCookie(cookie);
                firstFrame=new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
                phase="project";
                web.CoreWebView2.Navigate(Origin+"/");
                var frame=firstFrame.Task;
                if(await Task.WhenAny(frame,Task.Delay(18000))!=frame || !frame.Result)throw new TimeoutException();
                if(IsDisposed)return;
                welcome.Finish();
                TraceBoot("ready",elapsed);
                web.Focus();
            }catch(Exception ex){
                TraceBoot(phase+" "+ex.GetType().Name,elapsed);
                if(!IsDisposed)welcome.Fail(ex is WebView2RuntimeNotFoundException ? "请安装 Microsoft Edge WebView2 运行时" :
                    ex is InvalidDataException ? "请检查项目配置与本机账号" : "请检查协作服务和网络连接，再重试");
            }finally{firstFrame=null;booting=false;}
        }

        static void TraceBoot(string state,Stopwatch elapsed){
            try { File.WriteAllText(Path.Combine(Home,"desktop.log"),state+" "+elapsed.ElapsedMilliseconds+"ms"); }
            catch(IOException){}
            catch(UnauthorizedAccessException){}
        }

        sealed class Welcome : Panel {
            readonly Stopwatch clock=new Stopwatch();
            readonly System.Windows.Forms.Timer ticker=new System.Windows.Forms.Timer{Interval=16};
            readonly Button retry=new Button();
            readonly Image mark;
            readonly bool motion=SystemInformation.IsMenuAnimationEnabled && !SystemInformation.HighContrast;
            string text;
            public event EventHandler Again;
            public string Status {set{text=value;Invalidate();}}
            public Welcome(){
                DoubleBuffered=true;
                ResizeRedraw=true;
                BackColor=Canvas;
                using(var s=typeof(WorkspaceWindow).Assembly.GetManifestResourceStream("mark.png"))
                using(var bitmap=Image.FromStream(s))mark=new Bitmap(bitmap);
                ticker.Tick+=delegate{Invalidate(new Rectangle(Width/2-200,Height/2-250,400,460));};
                retry.Text="重新连接";
                retry.ForeColor=Color.White;
                retry.BackColor=Clay;
                retry.FlatStyle=FlatStyle.Flat;
                retry.FlatAppearance.BorderSize=0;
                retry.Visible=false;
                retry.Cursor=Cursors.Hand;
                retry.Click+=delegate {if(Again!=null)Again(this,EventArgs.Empty);};
                Controls.Add(retry);
            }
            protected override void Dispose(bool disposing){
                if(disposing){ticker.Dispose();mark.Dispose();}
                base.Dispose(disposing);
            }
            public void Begin(){
                Visible=true;BringToFront();retry.Visible=false;
                Status="正在连接工作台";
                clock.Restart();
                if(motion)ticker.Start();
            }
            public void Fail(string reason){ticker.Stop();Status=reason;retry.Visible=true;retry.Focus();}
            public void Finish(){ticker.Stop();Visible=false;}
            protected override void OnPaint(PaintEventArgs e){
                var g=e.Graphics;
                float s=g.DpiX/96f,x=Width/(2*s),y=Height/(2*s)-12;
                g.ScaleTransform(s,s);
                g.SmoothingMode=SmoothingMode.AntiAlias;
                g.InterpolationMode=InterpolationMode.HighQualityBicubic;
                var a=motion && !retry.Visible ? Math.Min(1,clock.Elapsed.TotalMilliseconds/430) : 1;
                float drift=(float)(12*Math.Pow(1-a,3));
                g.DrawImage(mark,x-35,y-91+drift,70,70);
                using(var title=new Font("Georgia",30,FontStyle.Bold,GraphicsUnit.Pixel))
                using(var status=new Font("Microsoft YaHei UI",13,FontStyle.Regular,GraphicsUnit.Pixel))
                using(var center=new StringFormat{Alignment=StringAlignment.Center})
                using(var ink=new SolidBrush(Ink))
                using(var muted=new SolidBrush(Color.FromArgb(108,87,75))){
                    g.DrawString("Handoff",title,ink,x,y-6+drift,center);
                    g.DrawString(text,status,muted,x,y+46,center);
                }
                if(retry.Visible){
                    retry.SetBounds((int)((x-57)*s),(int)((y+87)*s),(int)(114*s),(int)(34*s));
                }else{
                    double t=motion ? .5-.5*Math.Cos(clock.Elapsed.TotalSeconds*4.2) : .5;
                    float start=x-62+(float)t*84;
                    using(var track=new Pen(Color.FromArgb(231,218,204),3))
                    using(var stroke=new Pen(Clay,3)){
                        track.StartCap=track.EndCap=stroke.StartCap=stroke.EndCap=LineCap.Round;
                        g.DrawLine(track,x-62,y+86,x+62,y+86);
                        g.DrawLine(stroke,start,y+86,start+40,y+86);
                    }
                }
            }
        }
    }
}
