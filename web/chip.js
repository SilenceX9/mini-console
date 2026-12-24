// 首页中间的立体芯片：按硬件规格自动排布，什么机器都能画。
// 上面 GPU；中间超级核（大）夹在性能核之间，没有超级核就是性能核一排排；下面神经引擎、能效核、媒体引擎；两侧内存。
// 机器没有的部分不画；独立显卡单独一块基板；核心太多时几个合成一块（取平均）。M6 的排法就是这套规则的结果。
// 谁在工作谁升高发亮；四条走线上的光点是网络和磁盘流量。
// 只负责画；数据由 live.js 每秒喂一次 mcChip.set()。
(function(){
var cv=document.getElementById('chip');if(!cv)return;
var g=cv.getContext('2d'),still=matchMedia('(prefers-reduced-motion:reduce)').matches;
var COL={cpu:[63,142,245],gpu:[196,79,208],mem:[18,165,148],ane:[140,112,255],media:[110,170,215]},HOT=[[40,[45,105,215]],[70,[70,110,220]],[88,[217,130,43]],[102,[240,80,60]]];
var W=0,H=0,S=1,cx=0,cy=0,yaw=0,pitch=0,ty=0,tp=0,CY=1,SY=0,P=.5,focus='',dim={cpu:1,gpu:1,mem:1,ane:1,media:1},unit=[0,0,0],bw=0;
var cores=[],aim=null,gpu=0,mem=0,heat=45,flow=[0,0,0,0],dots=[[],[],[],[]];
function mix(a,b,t){return [a[0]+(b[0]-a[0])*t,a[1]+(b[1]-a[1])*t,a[2]+(b[2]-a[2])*t]}
function css(c,a){return 'rgba('+(c[0]|0)+','+(c[1]|0)+','+(c[2]|0)+','+a+')'}
function heatCol(v){for(var i=1;i<HOT.length;i++)if(v<HOT[i][0])return mix(HOT[i-1][1],HOT[i][1],Math.max(0,(v-HOT[i-1][0])/(HOT[i][0]-HOT[i-1][0])));return HOT[3][1]}
// 以芯片中心为原点；yaw 只在小范围里跟着鼠标动，所以永远只看得到 +x、+y 两个侧面
function pt(x,y,z){var a=x*CY-y*SY,b=x*SY+y*CY;return [cx+a*S,cy+b*P*S-z*S*.86]}
function poly(p,fill,stroke){g.beginPath();p.forEach(function(q,i){i?g.lineTo(q[0],q[1]):g.moveTo(q[0],q[1])});g.closePath();if(fill){g.fillStyle=fill;g.fill()}if(stroke){g.strokeStyle=stroke;g.stroke()}}
function box(x,y,w,d,z0,z1,top,l,r,edge){var a=pt(x,y,z1),b=pt(x+w,y,z1),c=pt(x+w,y+d,z1),e=pt(x,y+d,z1),b0=pt(x+w,y,z0),c0=pt(x+w,y+d,z0),e0=pt(x,y+d,z0);
poly([e,c,c0,e0],l);poly([b,c,c0,b0],r);poly([a,b,c,e],top,edge)}
// 光晕先画成小图存起来，之后只贴图，比每帧现算渐变省得多
var halo={};
function sprite(c){var k=(c[0]>>3)+','+(c[1]>>3)+','+(c[2]>>3);if(halo[k])return halo[k];var s=document.createElement('canvas');s.width=s.height=64;var x=s.getContext('2d'),q=x.createRadialGradient(32,32,0,32,32,32);q.addColorStop(0,css(c,1));q.addColorStop(.5,css(c,.32));q.addColorStop(1,css(c,0));x.fillStyle=q;x.fillRect(0,0,64,64);return halo[k]=s}
function glow(x,y,z,rad,c,a){if(a<.012)return;var p=pt(x,y,z),r=rad*S,o=g.globalAlpha;g.globalAlpha=Math.min(a,1);g.drawImage(sprite(c),p[0]-r,p[1]-r*.62,r*2,r*1.24);g.globalAlpha=o}
// 一根发光柱：v 是 0–1 的亮度
function pillar(x,y,w,d,h,v,c,k){var lit=mix([34,38,48],c,.18+v*.82),hi=mix(lit,[255,255,255],.12+v*.3),a=k;
g.globalAlpha=a;
var t0=pt(x,y+d,.5),t1=pt(x,y+d,.5+h),gl=g.createLinearGradient(0,t0[1],0,t1[1]);gl.addColorStop(0,css(mix([14,16,22],c,.12+v*.2),1));gl.addColorStop(1,css(mix([20,23,31],c,.22+v*.6),1));
var gr=g.createLinearGradient(0,t0[1],0,t1[1]);gr.addColorStop(0,css(mix([10,12,17],c,.08+v*.12),1));gr.addColorStop(1,css(mix([14,16,22],c,.14+v*.42),1));
box(x,y,w,d,.5,.5+h,css(lit,1),gl,gr,css(hi,.55+v*.45));g.globalAlpha=1}
/* ---------- 「正在用」的动画：只有在工作的方块才动，空闲的完全静止 ---------- */
var fx={}; // 每个方块自己的状态：高度弹簧、流光走到哪、刚醒来的光圈
function live(id,v,dt){var s=fx[id]||(fx[id]={h:0,u:0,run:Math.random()*4,on:0,ring:-1,awake:false,since:0});
if(still){s.h=v;s.on=v>.08?1:0;return s}
for(var i=0;i<4;i++){var q=dt/4;s.u+=((v-s.h)*16-s.u*8)*q;s.h+=s.u*q} // 像有阻尼的升降台，不弹不抖
s.h=Math.max(s.h,0);s.since+=dt;var act=s.awake?v>.05||s.since<4:v>.12; // 醒了至少亮 4 秒，忽高忽低时不闪
if(act!==s.awake){s.since=0;if(act)s.ring=0}s.awake=act;s.on+=((act?1:0)-s.on)*(1-Math.exp(-dt*(act?1.8:1)));
s.run+=dt*(.1+v*.2);if(s.ring>=0&&(s.ring+=dt/2.4)>1)s.ring=-1;return s}
function mixW(c,t){return mix(c,[255,255,255],t)}
// 醒来：底座荡开一圈光
function ripple(x,y,w,d,s,c,k){if(s.ring<0)return;var f=1-Math.pow(1-s.ring,3),o=f*1.15,p=[pt(x-o,y-o,.5),pt(x+w+o,y-o,.5),pt(x+w+o,y+d+o,.5),pt(x-o,y+d+o,.5)];g.lineWidth=2.2*(1-f)+.5;poly(p,null,css(mixW(c,.45),(1-f)*.7*k));g.lineWidth=1}
// 工作中：光带沿柱身上升，流光绕顶面边缘走，都越忙越快
function energy(x,y,w,d,h,v,s,c,k){var A=s.on*k;if(A<.03||still)return;var z=.5+h,hot=mixW(c,.6);g.globalCompositeOperation='lighter';
if(h>.5)for(var j=0;j<2;j++){var f=(s.run*.8+j*.5)%1,zz=.5+h*f,a=Math.sin(f*Math.PI)*A*(.3+v*.5),e=pt(x,y+d,zz),m=pt(x+w,y+d,zz),b=pt(x+w,y,zz);for(var u=0;u<7;u++){var za=Math.max(.5,zz-u*.1),zb=Math.max(.5,za-.1);if(za<=zb)break;var A1=pt(x,y+d,za),A2=pt(x+w,y+d,za),A3=pt(x+w,y,za),B1=pt(x,y+d,zb),B2=pt(x+w,y+d,zb),B3=pt(x+w,y,zb),sh=css(c,a*.6*Math.pow(1-u/7,1.6));poly([A1,A2,B2,B1],sh);poly([A2,A3,B3,B2],sh)}
g.strokeStyle=css(hot,a);g.beginPath();g.moveTo(e[0],e[1]);g.lineTo(m[0],m[1]);g.lineTo(b[0],b[1]);g.stroke()}
var per=2*(w+d),P0=function(q){q=((q%per)+per)%per;return q<w?pt(x+q,y,z):q<w+d?pt(x+w,y+q-w,z):q<2*w+d?pt(x+w-(q-w-d),y+d,z):pt(x,y+d-(q-2*w-d),z)},head=s.run*per*.55,len=per*.3,n=9;
g.lineCap='round';for(var i=0;i<n;i++){var t=(i+1)/n,p=P0(head-len*(1-i/n)),q=P0(head-len*(1-t));g.strokeStyle=css(mixW(c,.35+t*.6),A*t*t*(.55+v*.45));g.lineWidth=.8+t*1.3;g.beginPath();g.moveTo(p[0],p[1]);g.lineTo(q[0],q[1]);g.stroke()}
var hp=P0(head),R=S*.55;g.globalAlpha=A*(.4+v*.4);g.drawImage(sprite(mixW(c,.5)),hp[0]-R,hp[1]-R*.7,R*2,R*1.4);g.globalAlpha=1;g.lineCap='butt';g.lineWidth=1;g.globalCompositeOperation='source-over'}
var GAP=.42;
/* ---------- 排布：由硬件规格算出每块的位置 ---------- */
var L=null; // {gpu,cpu,units,mem:[[x,y,宽,深]…],plates,hx,hy,k}
// n 块排成 rows 行铺满一块区域，多出来的摊到前几行，不留空洞
function fill(n,rows,x,y,w,d){var out=[],i=0,h=(d-(rows-1)*GAP)/rows;for(var q=0;q<rows;q++){var c=Math.floor(n/rows)+(q<n%rows?1:0),cw=(w-(c-1)*GAP)/c;for(var j=0;j<c;j++,i++)out.push([x+j*(cw+GAP),y+q*(h+GAP),cw,h])}return out}
// 太多就合并：返回每块代表哪些下标
function pack(ids,max){var k=Math.ceil(ids.length/max),out=[];for(var i=0;i<ids.length;i+=k)out.push(ids.slice(i,i+k));return out}
function build(hw){var T=hw.types,by={S:[],P:[],E:[]},M=T.indexOf('M')>=0;
for(var i=0;i<hw.n;i++)by[T[i]==='E'?'E':T[i]==='P'&&M?'S':'P'].push(i);
if(!by.P.length&&!by.S.length){by.P=by.E;by.E=[]} // 全是同一种小核的机器，当普通核心排
var S_=pack(by.S,8),P_=pack(by.P,40),E_=pack(by.E,24),small=!hw.gpu&&hw.n<=8,w=small?8.6:hw.n+hw.gpu>56?15.4:13.2,x=-w/2,y=0,o={gpu:[],cpu:[],units:[],mem:[],plates:[]},put=function(list,boxes){boxes.forEach(function(b,i){o.cpu.push({b:b,ids:list[i]})})};
if(hw.gpu){var n=Math.min(hw.gpu,40),rows=n<=5?1:n<=16?2:n<=32?3:4,dg=[0,2.7,5.6,6.6,7.8][rows];o.gpu=fill(n,rows,x,y,w,dg);
if(hw.discrete){o.plates.push([x-.6,y-.6,w+1.2,dg+1.2]);y+=dg+2.1}else y+=dg+.8}
var y0=hw.gpu&&!hw.discrete?0:y;
// 第一排：大核心
var pn=P_.length,sn=S_.length,d=3.5;
if(sn){var sr=sn>3?2:1,pr=pn>8?3:pn>1?2:1,sc=Math.ceil(sn/sr),pc=Math.ceil(pn/pr),u=(w-(sc+pc-1)*GAP)/(sc*1.06+pc),lc=Math.ceil(pc/2),lw=lc*u+(lc-1)*GAP,rc=pc-lc,rw=rc*u+(rc-1)*GAP,sw=sc*u*1.06+(sc-1)*GAP,ln=Math.min(pn,lc*pr);d=pr>2||sr>1?4.4:3.5;
if(ln)put(P_.slice(0,ln),fill(ln,Math.min(pr,ln),x,y,lw,d));put(S_,fill(sn,sr,x+(ln?lw+GAP:0),y,sw,d));if(pn>ln)put(P_.slice(ln),fill(pn-ln,Math.min(pr,pn-ln),x+lw+sw+2*GAP,y,rw,d))}
else{var pr2=pn<=(small?2:6)?1:pn<=14?2:pn<=27?3:4;d=small?[0,4.6,6.4][pr2]:[0,3.5,4,5.4,6.8][pr2]*(hw.gpu?1:1.4);put(P_,fill(pn,pr2,x,y,w,d))}
y+=d;
// 第二排：神经引擎 | 能效核 | 媒体引擎
var an=Math.min(hw.ane,2),en=E_.length;if(an||en||hw.media){y+=GAP;var er=en>12?3:en>3?2:1,db=en>3||an>1?3.54:1.9,side=en?2.9:(w-(an&&hw.media?GAP:0))/((an?1:0)+(hw.media?1:0)||1),ex=x,ew=w;
if(an){fill(an,an,x,y,side,db).forEach(function(b,i){o.units.push({b:b,k:'ane',i:i})});ex+=side+GAP;ew-=side+GAP}
if(hw.media){o.units.push({b:[x+w-side,y,side,db],k:'media',i:2});ew-=side+GAP}
if(en)put(E_,fill(en,er,ex,y,ew,db));y+=db}
o.plates.push([x-.6,y0-.67,w+1.2,y-y0+1.34]);
// 居中，再放两侧内存
var D=y,sh=function(b){b[1]-=D/2};o.gpu.concat(o.plates).forEach(sh);o.cpu.concat(o.units).forEach(function(c){sh(c.b)});
o.hx=w/2+3.8;o.hy=D/2+1.97;var m=hw.mem<=4?2:hw.mem<=8?4:8,p=Math.min((D+1.9)/m,3);
for(var s=0;s<2;s++)for(i=0;i<m;i++)o.mem.push([s?w/2+1.4:-w/2-3,(m/2-i-1)*p+.19,1.6,p-.38]);
o.k=Math.min(38.6/(o.hx*2+o.hy*2),1.3);o.paths=makePaths(o.hx,o.hy,25/o.k);return o}
// 神经引擎、媒体引擎只有数据量（GB/s），换算成 0–1
function busy(v){return v>.02?Math.min(.25+.75*Math.sqrt(v/8),1):0}
// 走线：从基板边缘出去，拐一次弯；[起点…终点]，in 表示往芯片里流
var LANES=[-1.5,0,1.5],PORT=[{ax:'x',s:-1,i:true},{ax:'y',s:-1,i:false},{ax:'y',s:1,i:true},{ax:'x',s:1,i:false}];
function makePaths(hx,hy,end){return PORT.map(function(p){return LANES.map(function(_,l){var e=p.ax==='x'?hx:hy,o=LANES[l],k=e+2.6+l*.9,j=o*1.75,f=function(a,b){return p.ax==='x'?[a*p.s,b]:[b,a*p.s]},a=[f(e,o),f(k,o),f(k+Math.abs(j-o),j),f(Math.max(end,k+3),j)],len=[0];for(var i=1;i<4;i++)len.push(len[i-1]+Math.hypot(a[i][0]-a[i-1][0],a[i][1]-a[i-1][1]));return {p:a,len:len}})})}
function at(q,s){for(var i=1;i<4;i++)if(s<=q.len[i]||i===3){var t=(s-q.len[i-1])/(q.len[i]-q.len[i-1]);return [q.p[i-1][0]+(q.p[i][0]-q.p[i-1][0])*t,q.p[i-1][1]+(q.p[i][1]-q.p[i-1][1])*t]}}
function level(v){return v>1024?Math.min(Math.log(v/1024)/Math.log(102400),1):0}
var last=0,spin=0,hurry=1; // hurry：拖时间轴时柱子要跟得上手
function draw(ts){var dt=Math.min((ts-last)/1000,.1)||.03;last=ts;
var e=1-Math.exp(-dt*5),up=1-Math.exp(-dt*hurry/1.1),dn=1-Math.exp(-dt*hurry/(hurry>1?1.1:2.6));if(still)e=up=dn=1;var ease=function(o,v){return o+(v-o)*(v>o?up:dn)};
if(!L)return;
if(aim){if(cores.length!==aim.cores.length)cores=aim.cores.map(function(){return 0});cores=cores.map(function(v,i){return ease(v,Math.max(aim.cores[i],0)/100)});gpu=ease(gpu,Math.max(aim.gpu,0)/100);mem=ease(mem,Math.max(aim.mem,0)/100);heat+=(Math.max(aim.hot,35)-heat)*up*.6;var u=aim.units;if(u){bw=ease(bw,Math.min(u.bw/60,1));[u.ane[0],u.ane[1],u.media].forEach(function(v,i){unit[i]=ease(unit[i],busy(v))})}[aim.nin,aim.nout,aim.dr,aim.dw].forEach(function(v,i){flow[i]=ease(flow[i],level(v))})}
born+=dt;
yaw+=(ty-yaw)*e;pitch+=(tp-pitch)*e;['cpu','gpu','mem','ane','media'].forEach(function(k){dim[k]+=((focus&&focus!==k&&focus!=='hot'?.28:1)-dim[k])*e*.7});
var th=Math.PI/4+yaw;CY=Math.cos(th);SY=Math.sin(th);P=.52+pitch;
var dpr=Math.min(window.devicePixelRatio||1,1.5);if(cv.width!==Math.round(W*dpr)||cv.height!==Math.round(H*dpr)){cv.width=Math.round(W*dpr);cv.height=Math.round(H*dpr)}
g.setTransform(dpr,0,0,dpr,0,0);g.clearRect(0,0,W,H);g.lineJoin='round';
var hc=heatCol(heat),hv=Math.min(Math.max((heat-35)/65,0),1);
g.globalCompositeOperation='lighter';glow(0,0,0,21/L.k,hc,.2+hv*.22);g.globalCompositeOperation='source-over';
// 走线和光点
L.paths.forEach(function(Ls,i){var f=flow[i];Ls.forEach(function(q_){var a=pt(q_.p[0][0],q_.p[0][1],0),z=pt(q_.p[3][0],q_.p[3][1],0),q=g.createLinearGradient(a[0],a[1],z[0],z[1]);q.addColorStop(0,'rgba(120,150,205,'+(.3+f*.25)+')');q.addColorStop(.55,'rgba(120,150,205,'+(.13+f*.1)+')');q.addColorStop(1,'rgba(120,150,205,0)');
g.beginPath();q_.p.forEach(function(p,j){var s=pt(p[0],p[1],0);j?g.lineTo(s[0],s[1]):g.moveTo(s[0],s[1])});g.strokeStyle=q;g.lineWidth=1;g.stroke()});
if(still)return;
var D=dots[i];if(f>.02&&Math.random()<dt*(.8+f*7)&&D.length<26)D.push({l:Math.random()*3|0,s:0,v:3.6+f*5+Math.random()*1.2});
g.globalCompositeOperation='lighter';
for(var k=D.length-1;k>=0;k--){var d=D[k],q_=Ls[d.l],T=q_.len[3];d.s+=d.v*dt;if(d.s>T){D.splice(k,1);continue}
var pos=PORT[i].i?T-d.s:d.s,dir=PORT[i].i?1:-1,A=at(q_,pos),B=at(q_,Math.max(0,Math.min(T,pos+dir*(1+f*1.6)))),pa=pt(A[0],A[1],0),pb=pt(B[0],B[1],0),fade=Math.min(1,(T-pos)/11),tr=g.createLinearGradient(pa[0],pa[1],pb[0],pb[1]);
tr.addColorStop(0,'rgba(170,215,255,'+.95*fade+')');tr.addColorStop(1,'rgba(80,150,255,0)');g.strokeStyle=tr;g.lineWidth=1.8;g.lineCap='round';g.beginPath();g.moveTo(pa[0],pa[1]);g.lineTo(pb[0],pb[1]);g.stroke();
glow(A[0],A[1],0,.75,[120,185,255],.55*fade)}
g.globalCompositeOperation='source-over'});
g.lineCap='butt';g.lineWidth=1;
// 基板和芯片
var hx=L.hx,hy=L.hy;box(-hx,-hy,hx*2,hy*2,-.55,0,'#0f131b','#0a0d13','#07090e','rgba(150,175,225,.2)');
var by=pt(-hx,hy,-.55),bx=pt(hx,-hy,-.55),bm=pt(hx,hy,-.55);g.globalCompositeOperation='lighter';g.strokeStyle=css(hc,.4+hv*.4);g.lineWidth=1.5;g.beginPath();g.moveTo(by[0],by[1]);g.lineTo(bm[0],bm[1]);g.lineTo(bx[0],bx[1]);g.stroke();g.lineWidth=1;g.globalCompositeOperation='source-over';
L.plates.forEach(function(b){box(b[0],b[1],b[2],b[3],0,.5,'#131824','#0d1119','#0a0d14','rgba(160,185,235,.26)')});
// 方块按离镜头远近排序再画；刚切到一台机器时，从远到近依次升起
var items=[],sec=ts/1000,rise=function(b){if(still)return 1;var q=Math.min(Math.max((born-.15-(b[0]+b[1]+20)*.022)/1.3,0),1);return 1-Math.pow(1-q,3)},add=function(b,h,v,k,s,raw){var q=rise(b);items.push([b[0]+b[2]/2+b[1]+b[3]/2,b[0],b[1],b[2],b[3],.22+h*q,v*q,k,s,raw*q])};
L.gpu.forEach(function(b,i){var n=L.gpu.length,v=Math.min(Math.max(gpu*n-i,0),1),s=live('g'+i,gpu>.03?v:v*.05,dt*hurry);add(b,s.h*1.15,v,'gpu',s,v*(.35+.65*gpu))});
L.cpu.forEach(function(c,i){var v=c.ids.reduce(function(a,j){return a+(cores[j]||0)},0)/c.ids.length,s=live('c'+i,v,dt*hurry);add(c.b,s.h*3.6,.04+v*.96,'cpu',s,v)});
L.units.forEach(function(c){var v=unit[c.i],s=live('u'+c.i,v,dt*hurry);add(c.b,s.h*1.8,v,c.k,s,v)});
// 内存：占用决定亮几格；读写越多，一道亮波沿着格子缓缓扫过
L.mem.forEach(function(b,i){var n=L.mem.length,v=Math.min(Math.max(mem*n-i,0),1),wv=still?0:Math.pow(Math.max(0,Math.sin(sec*.9-i*4.4/n)),6)*bw;v*=.78+.22*wv;add(b,v*.6+wv*v*.16-.04,v*.8+wv*v*.2,'mem',null,0)});
g.globalCompositeOperation='lighter';items.forEach(function(t){glow(t[1]+t[3]/2,t[2]+t[4]/2,.5,2.7,COL[t[7]],t[6]*.3*dim[t[7]])});g.globalCompositeOperation='source-over';
items.forEach(function(t){if(t[8])ripple(t[1],t[2],t[3],t[4],t[8],COL[t[7]],dim[t[7]])});
items.sort(function(a,b){return a[0]-b[0]}).forEach(function(t){pillar(t[1],t[2],t[3],t[4],t[5],t[6],COL[t[7]],.35+.65*dim[t[7]]);if(t[8])energy(t[1],t[2],t[3],t[4],t[5],t[9],t[8],COL[t[7]],dim[t[7]])});
g.globalCompositeOperation='lighter';items.forEach(function(t){glow(t[1]+t[3]/2,t[2]+t[4]/2,.5+t[5],1.9,COL[t[7]],t[6]*t[6]*.34*dim[t[7]])});g.globalCompositeOperation='source-over'}
// 换机器或规格变了：淡出旧的，重排，再从平地升起
var born=0,sig='',next=null,swap=0;
// 只看规格，不看这一秒读没读到，免得偶尔读空一次就重排
function spec(n,hw){hw=hw||{};return {n:hw.cores||n.cores.length||1,types:hw.types||[],gpu:hw.gpuCores||0,discrete:!!hw.discrete,mem:hw.memGB||16,ane:hw.ane||0,media:!!hw.media}}
function apply(){L=build(next.hw);sig=next.sig;aim=next.n;next=null;born=0;fx={};cores=[];gpu=mem=bw=0;unit=[0,0,0];flow=[0,0,0,0];dots=[[],[],[],[]];heat=Math.max(aim.hot,35);size();cv.style.opacity=1}
function size(){W=cv.clientWidth;H=cv.clientHeight;S=Math.min(W/34,H/24)*(L?L.k:1);cx=W/2;cy=H*.535;if(still&&W)draw(performance.now())}
var box_=cv.parentNode;
if(!still)box_.addEventListener('pointermove',function(e){if(e.pointerType!=='mouse')return;var r=box_.getBoundingClientRect();ty=((e.clientX-r.left)/r.width-.5)*-.34;tp=((e.clientY-r.top)/r.height-.5)*-.12});
box_.addEventListener('pointerleave',function(){ty=0;tp=0});
document.querySelectorAll('#tiles .mtile').forEach(function(t){['pointerenter','focus'].forEach(function(n){t.addEventListener(n,function(){focus=t.dataset.k})});['pointerleave','blur'].forEach(function(n){t.addEventListener(n,function(){focus=''})})});
new ResizeObserver(size).observe(cv);size();
// 看不见就不画。平时 60 帧，流光才顺；窗口不在前台或一分钟没动静就降到约 24 帧
var seen=true,run=false,touched=performance.now();['pointermove','keydown','wheel'].forEach(function(n){window.addEventListener(n,function(){touched=performance.now()},{passive:true})});new IntersectionObserver(function(l){seen=l[0].isIntersecting;kick()}).observe(cv);
function loop(ts){if(document.hidden||!seen){run=false;return}if(ts-last>(document.hasFocus()&&ts-touched<60000?14:40))draw(ts);requestAnimationFrame(loop)}
function kick(){if(still||run||document.hidden||!seen)return;run=true;last=performance.now();requestAnimationFrame(loop)}
document.addEventListener('visibilitychange',kick);kick();
window.mcChip={set:function(n,hw,id){var h=spec(n,hw),k=(id||'')+JSON.stringify(h);
if(k!==sig){next={hw:h,sig:k,n:n};if(!L||still)apply();else if(!swap){cv.style.opacity=0;swap=setTimeout(function(){swap=0;if(next)apply()},450)}return}
if(next){next=null;clearTimeout(swap);swap=0;cv.style.opacity=1}
aim=n;if(still||performance.now()-last>900)draw(performance.now())},hurry:function(v){hurry=v?5:1},build:build};
})();
