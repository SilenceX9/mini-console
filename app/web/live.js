// 实时负载：接 /api/live 的推送，画首页四块指标、「谁在用」和硬件页。
(function(){
var M=window.mc;if(!M)return;
var h=M.h,K={cpu:0,gpu:1,mem:2,hot:3,sysW:4,gpuW:5,nin:6,nout:7,dr:8,dw:9},BLUE='#4b93f0',ORANGE='#e0793f',HUE={cpu:'#3f8ef5',gpu:'#c44fd0',mem:'#12a594',hot:'#d9822b'};
function $(s,r){return (r||document).querySelector(s)}
function $$(s,r){return [].slice.call((r||document).querySelectorAll(s))}
function n1(v){return v<0||v===undefined?'—':v>=100?String(Math.round(v)):v.toFixed(1)}
function n0(v){return v<0||v===undefined?'—':String(Math.round(v))}
function np(v){return v<0?'—':v<10&&v>=.05?v.toFixed(1):String(Math.round(v))} // 占比：小的留一位小数
function rate(v){if(v<0)return ['—',''];if(v<1024)return ['0','KB/s'];if(v<1048576)return [n0(v/1024),'KB/s'];if(v<1073741824)return [n1(v/1048576),'MB/s'];return [n1(v/1073741824),'GB/s']}
function rs(v){return rate(v).join(' ')}
function unit(v,u){return v+'<i>'+u+'</i>'}
var sys=null,now=null,procs=[],buf=[],still=matchMedia('(prefers-reduced-motion:reduce)').matches;
function vals(l){return [l.cpu,l.gpu,l.mem,l.hot,l.sysW,l.gpuW,l.nin,l.nout,l.dr,l.dw]}

/* ---------- 画线 ---------- */
// o: {t0,t1,min,max,step,s:[[取值下标,颜色]…],area,band,hover,grid}
function plot(cv,rows,o){var dpr=window.devicePixelRatio||1,w=cv.clientWidth,H=cv.clientHeight;if(!w||!H)return;
if(cv.width!==Math.round(w*dpr)||cv.height!==Math.round(H*dpr)){cv.width=Math.round(w*dpr);cv.height=Math.round(H*dpr)}
var g=cv.getContext('2d');g.setTransform(dpr,0,0,dpr,0,0);g.clearRect(0,0,w,H);
var top=o.grid?6:3,bot=o.grid?1:0,X=function(t){return (t-o.t0)/(o.t1-o.t0)*(w-(o.pad||0))},Y=function(v){return H-bot-(Math.min(Math.max(v,o.min),o.max)-o.min)/(o.max-o.min||1)*(H-top-bot)};
if(o.grid){g.fillStyle='rgba(255,255,255,.055)';[0,.5,1].forEach(function(f){g.fillRect(0,Math.round(Y(o.min+(o.max-o.min)*f)),w,1)})}
o.s.forEach(function(s,si){var segs=[],cur=null,last=0;
rows.forEach(function(r){var v=r.a[s[0]];if(r.t<o.t0-o.step*2||v===undefined)return;if(v<0||(last&&r.t-last>o.step*2.6)){cur=null}last=r.t;if(v<0)return;if(!cur){cur=[];segs.push(cur)}cur.push([X(r.t),Y(v),r.m?Y(r.m[s[0]]):0])});
segs.forEach(function(p){
if(o.band&&si===0&&p.length>1){g.beginPath();p.forEach(function(q,i){i?g.lineTo(q[0],q[2]):g.moveTo(q[0],q[2])});for(var i=p.length-1;i>=0;i--)g.lineTo(p[i][0],p[i][1]);g.closePath();g.globalAlpha=.2;g.fillStyle=s[1];g.fill();g.globalAlpha=1}
if(o.area&&si===0){g.beginPath();g.moveTo(p[0][0],H);p.forEach(function(q){g.lineTo(q[0],q[1])});g.lineTo(p[p.length-1][0],H);g.closePath();var gd=g.createLinearGradient(0,o.grid?0:top,0,H);gd.addColorStop(0,s[1]+'66');gd.addColorStop(1,s[1]+'00');g.fillStyle=gd;g.fill()}
g.beginPath();p.forEach(function(q,i){i?g.lineTo(q[0],q[1]):g.moveTo(q[0],q[1])});if(p.length===1){g.fillStyle=s[1];g.beginPath();g.arc(p[0][0],p[0][1],2.2,0,7);g.fill();return}g.strokeStyle=s[1];g.lineWidth=o.thin?1.25:1.75;g.lineJoin='round';g.shadowColor=s[1];g.shadowBlur=o.thin?4:9;g.stroke();g.shadowBlur=0});
if(o.dot&&cur&&cur.length){var q=cur[cur.length-1],x=q[0];g.shadowColor=s[1];g.shadowBlur=12;g.fillStyle='#fff';g.beginPath();g.arc(x,q[1],2.4,0,7);g.fill();g.shadowBlur=0}});
if(o.hover){var x=X(o.hover.t);g.fillStyle='rgba(255,255,255,.28)';g.fillRect(Math.round(x),0,1,H);o.s.forEach(function(s){var v=o.hover.a[s[0]];if(v<0)return;g.beginPath();g.arc(x,Y(v),4,0,7);g.fillStyle='#141518';g.fill();g.beginPath();g.arc(x,Y(v),2.75,0,7);g.fillStyle=s[1];g.fill()})}}
window.mcPlot=plot;
function nice(v,base){if(v<=0)return base;var m=v*1.1,p=base;while(p<m){if(p*2>=m)return p*2;if(p*5>=m)return p*5;p*=10}return p}

/* ---------- 文案 ---------- */
function coreGroups(o,l){o=o||sys;l=l||now;var t=o&&o.types||[],names={E:T('能效核'),M:T('性能核'),P:t.indexOf('M')>=0?T('超级核'):T('性能核')},out=[];
['P','M','E'].forEach(function(k){var ids=[];t.forEach(function(x,i){if(x===k)ids.push(i)});if(ids.length)out.push({name:names[k],ids:ids})});
if(!out.length&&l)out.push({name:T('核心'),ids:l.cores.map(function(_,i){return i})});return out}
function avg(ids,l){l=l||now;return ids.reduce(function(a,i){return a+(l.cores[i]||0)},0)/(ids.length||1)}
function gpuSub(){var t=topOf('gpu');return [t&&t.gpu>=1?T('{0} 占 {1}',t.name,n0(t.gpu)+'%'):'',now.swing?T('忙闲交替'):''].filter(Boolean).join(' · ')}
function topOf(k){return procs.slice().sort(function(a,b){return b[k]-a[k]})[0]}
var PRESS={1:[T('充足'),'ok'],2:[T('偏紧'),'warn'],4:[T('不足'),'bad']},HEAT={'-1':['',''],0:[T('未降频'),'ok'],1:[T('轻微降频'),'warn'],2:[T('明显降频'),'bad']};
function press(){return PRESS[now.press]||['','']}
function heat(){return HEAT[Math.min(now.thermal,2)]||['','']}

/* ---------- 首页四块 ---------- */
var tiles=$$('#tiles .mtile'),SPAN=120;
// CPU、GPU 的大数字是最近 1 分钟平均：渲染时 GPU 会在满载和空闲之间来回切，按秒看只会乱跳
var AVG='<em>'+T('1 分钟平均')+'</em>';
function setTile(k,big,note,sub,lv){var t=$('#tiles [data-k="'+k+'"]');$('b',t).innerHTML=big;$('small',t).textContent=note;$('small',t).className=lv||'';$('p',t).textContent=sub}
function setPorts(l){$$('#tiles .port').forEach(function(e){var k=e.className.split(' ')[1],v=rate(l[k]);e.lastElementChild.innerHTML=unit(v[0],v[1])})}
function hotName(t){var e=$('#tiles [data-k=hot] .mt-hd span');if(e)e.textContent=T('{0}温度',T(t||T('芯片')))}
// 回看某一刻：核心没有分开存，芯片图按总占用均摊
var past=null,easeOff=0;
function whoTop(k,f){if(cur||!past.who)return '';var u=past.who.top.slice().sort(function(a,b){return b[k]-a[k]})[0];return u&&f(u)?T('{0} 占 {1}',u.name,f(u)):''}
function drawPast(){var a=past.row,v=function(i){return a&&a[i]>=0?a[i]:-1},d=devs[cur],hw=cur?d&&d.hw:sys,big=function(i,u){return v(i)<0?'—':unit(n0(v(i)),u)};hotName(hw&&hw.tempOf);deck.classList.remove('off');
$('#cname').textContent=a?'':T('这个时间没有记录');
setTile('cpu',big(0,'%'),'',whoTop('cpu',function(u){return u.cpu>=1?np(u.cpu)+'%':''}));setTile('gpu',big(1,'%'),v(5)<0?'':n1(v(5))+' W',whoTop('gpu',function(u){return u.gpu>=1?np(u.gpu)+'%':''}));
setTile('mem',big(2,'%'),'',whoTop('mb',function(u){return u.mb?M.mb(u.mb):''}));setTile('hot',v(3)<=0?'—':unit(n0(v(3)),'°C'),'',v(4)<0?'':T('整机 {0} W',n0(v(4))));setPorts({nin:v(6),nout:v(7),dr:v(8),dw:v(9)});
if(window.mcChip&&hw){var n=hw.cores||raw&&raw.cores.length||1,c=[];for(var i=0;i<n;i++)c.push(Math.max(v(0),0));mcChip.set({cores:c,gpu:Math.max(v(1),0),mem:Math.max(v(2),0),hot:v(3)>0?v(3):35,nin:v(6),nout:v(7),dr:v(8),dw:v(9),units:{bw:0,ane:[0,0],media:0}},hw,cur)}
drawSparks();drawWho()}
window.mcLive={HUE:HUE,dev:function(){return cur},past:function(p){if(!deck)return;var was=past;past=p;clearTimeout(easeOff);if(window.mcChip){if(p)mcChip.hurry(true);else easeOff=setTimeout(function(){mcChip.hurry(false)},900)}
if(p)return drawPast();if(!was)return;$('#cname').textContent='';if(cur)showDev();else{if(raw&&window.mcChip)mcChip.set(raw,sys);drawTiles()}drawSparks();drawWho()}};
function drawTiles(){if(!tiles.length)return;if(past)return drawPast();if(cur)return drawDev();if(!now)return;hotName();var set=setTile;
set('cpu',unit(n0(now.cpu),'%')+AVG,T('负载 {0}',now.load.toFixed(1)),coreGroups().map(function(c){return c.name+' '+n0(avg(c.ids))+'%'}).join(' · '));
set('gpu',unit(n0(now.gpu),'%')+AVG,now.gpuW<0?'':n1(now.gpuW)+' W',gpuSub()||(now.gpu<3?T('空闲'):''));
set('mem',unit(n0(now.mem),'%'),press()[0],T('已用 {0} / {1} GB · 换出 {2} GB',n1(now.app+now.wired+now.comp),n0(now.total),n1(now.swapU)),press()[1]);
set('hot',unit(n0(now.hot),'°C'),heat()[0],[now.sysW<0?'':T('整机 {0} W',n0(now.sysW)),now.thermal>0?T('忙完会自动恢复'):now.fan<0?'':T('风扇 {0} 转',n0(now.fan))].filter(Boolean).join(' · ')||T('读不到传感器'),heat()[1]);
setPorts(now)}
var skew=null;
function drawSparks(){if(past){tiles.forEach(function(e){var k=e.dataset.k,i=K[k];plot($('canvas',e),past.rows,{t0:past.t-7200,t1:past.t,min:k==='hot'?30:0,max:k==='hot'?110:100,step:past.step,s:[[i,HUE[k]]],area:true,dot:1,pad:7})});return}var d=devs[cur],t=Date.now()/1000-(skew||0),rows=cur?d?d.buf:[]:buf;tiles.forEach(function(e){var k=e.dataset.k,i=K[k];plot($('canvas',e),rows,{t0:t-SPAN,t1:t,min:k==='hot'?30:0,max:k==='hot'?110:100,step:cur?6:1,s:[[i,HUE[k]]],area:true,dot:1,pad:7})})}
// 小曲线每秒只在数据到时画一次（一秒才挪 2 个像素，逐帧画看不出区别）

/* ---------- 其他设备：首页可切过去看，设备自己的页面固定看它 ---------- */
var landed=false,deck=$('#tiles'),fixed=deck&&deck.dataset.dev||'',urlDev=!fixed&&deck&&M.urlGet('dev',/^[\w-]+$/),cur=fixed||(deck?urlDev||M.store('dev')||'':''),devs={};
function addDev(v){var d=devs[v.id],isNew=!d;if(isNew)d=devs[v.id]={pend:[],buf:[],textAt:0,now:null};var same=d.name===v.name;d.id=v.id;d.name=v.name;d.hw=v.hw;d.every=v.every;d.last=v.last;
if(v.hist)d.buf=v.hist.map(function(r){return {t:r[0],a:[r[1],r[2],r[3],r[4]]}});
var l=v.live;if(l){if(!v.hist)d.buf.push({t:l.t/1000,a:[l.cpu,l.gpu,l.mem,l.hot]});if(d.buf.length>150)d.buf.shift();d.raw=l;d.pend.push(l);
if(!d.now||l.t-d.textAt>=4900||v.hist){d.now=calm(d.pend);d.pend=[];d.textAt=l.t}}
if(!v.hist&&(isNew||!same))drawDevs();if(v.id===cur&&!v.hist)showDev()}
// 多久没消息算离线：30 秒，报得慢的按它自己的间隔放宽
function offline(d){return !d||!d.raw||Date.now()/1000-(skew||0)-d.raw.t/1000>Math.max(30,(d.every||0)*2.5)}
function showDev(){var d=devs[cur];if(!d)return;if(past)return drawPast();d.off=offline(d);drawDev();
if(window.mcChip&&d.hw){var z={cores:[],gpu:0,mem:0,hot:35,nin:0,nout:0,dr:0,dw:0,units:{bw:0,ane:[0,0],media:0}};mcChip.set(d.off?Object.assign(z,{cores:Array(d.hw.cores).fill(0)}):d.raw,d.hw,cur)}}
function drawDev(){var d=devs[cur],l=d&&d.now;$('#cname').textContent=d?(d.off?(d.last?T('{0} · 离线，最后在线 {1}',d.hw.chip,M.when(d.last)):T('{0} · 离线',d.hw.chip)):d.hw.chip):'';deck.classList.toggle('off',!!(d&&d.off));if(!d)return;hotName(d.hw.tempOf);
if(d.off||!l){['cpu','gpu','mem','hot'].forEach(function(k){setTile(k,'—','','')});setPorts({nin:-1,nout:-1,dr:-1,dw:-1});return}
setTile('cpu',unit(n0(l.cpu),'%')+AVG,T('{0} 核',d.hw.cores),d.hw.types.length?coreGroups(d.hw,l).map(function(c){return c.name+' '+n0(avg(c.ids,l))+'%'}).join(' · '):'');
setTile('gpu',l.gpu<0?'—':unit(n0(l.gpu),'%')+AVG,l.gpuW>=0?n1(l.gpuW)+' W':'',l.gpu<0?T('读不到占用'):[d.hw.gpuName||(d.hw.discrete?'':T('{0} 核',d.hw.gpuCores)),l.gpuMem>=0&&d.hw.gpuMemGB?T('显存 {0} / {1} GB',n1(l.gpuMem),d.hw.gpuMemGB):'',l.swing?T('忙闲交替'):''].filter(Boolean).join(' · '));
setTile('mem',l.mem<0?'—':unit(n0(l.mem),'%'),'',l.mem<0?'':T('已用 {0} / {1} GB',n1(l.used),d.hw.memGB));
setTile('hot',l.hot<=0?'—':unit(n0(l.hot),'°C'),'',l.hot<=0?T('读不到传感器'):l.sysW<0?'':T('整机 {0} W',n0(l.sysW)));setPorts(l)}
function checkOff(){var d=devs[cur];if(d&&offline(d)!==!!d.off)showDev()}
function drawDevs(){if(!deck)return;var l=Object.keys(devs),box=$('#devs');if(!fixed&&cur&&!devs[cur])cur='';
if(box){box.hidden=!l.length;box.innerHTML=[''].concat(l).map(function(id){return '<button type="button" data-dev="'+h(id)+'" class="'+(id===cur?'on':'')+'" aria-pressed="'+(id===cur)+'">'+h(id?devs[id].name:M.site.short)+'</button>'}).join('')+'<a class="devadd" href="/connect" title="'+T('添加设备')+'" aria-label="'+T('添加设备')+'">+</a>';tiles.forEach(function(t){t.setAttribute('href',cur?'/s/'+cur:'/hw')})}
if(cur)showDev();else if(!past){$('#cname').textContent='';deck.classList.remove('off')}}
if($('#devs'))$('#devs').onclick=function(e){var b=e.target.closest('[data-dev]');if(!b||b.dataset.dev===cur)return;cur=b.dataset.dev;M.store('dev',cur);M.urlSet('dev',cur);if(window.mcDay)mcDay.dev(cur);drawDevs();if(!cur){if(raw&&window.mcChip&&!past)mcChip.set(raw,sys);drawTiles()}drawSparks();drawWho();M.home()};

/* ---------- 谁在用 ---------- */
var by=M.store('whoby')||'cpu';
// 进程占用只有控制台这台机器有；看别的设备时整块收起，免得被当成那台的
function drawWho(){var box=$('#who');if(!box)return;box.closest('section').hidden=!!cur;if(cur)return;$('#whottl').textContent=past?T('当时谁在用'):T('谁在用');$('#whosub').textContent=past?past.who&&past.who.part?T('当时只记录了服务'):'':by==='mb'?'':T('1 分钟平均');$$('#whoby button').forEach(function(b){b.classList.toggle('on',b.dataset.by===by)});
var list=past?past.who?past.who.top:[]:procs;if(!past&&!procs.length)return;
var a=list.slice().sort(function(x,y){return y[by]-x[by]}).filter(function(u){return by==='mb'||u[by]>=.1}).slice(0,6),mx=a.length?a[0][by]:1;
box.innerHTML=a.map(function(u){var s=u.id&&M.svc(u.id);return '<div class="wrow '+by+'"'+(s?' data-open="'+h(u.id)+'" tabindex="0" role="button"':'')+'><span>'+h(u.name)+(u.n>1?'<em>×'+u.n+'</em>':'')+'</span><b>'+(by==='mb'?M.mb(u.mb):np(u[by])+'%')+'</b><i><u style="width:'+Math.max(u[by]*100/mx,1)+'%"></u></i></div>'}).join('')||'<p class="mut">'+(past?past.who?T('当时空闲'):T('这个时间没有记录'):T('当前空闲'))+'</p>'}
var wb=$('#whoby');if(wb)wb.addEventListener('click',function(e){var b=e.target.closest('[data-by]');if(b){by=b.dataset.by;M.store('whoby',by);drawWho()}});

/* ---------- 硬件页 ---------- */
var charts=$('#charts'),RNG=/^(live|1h|24h|7d|90d)$/,range=M.urlGet('r',RNG)||M.store('hwr')||'live',data=null,hover=null,sortBy=M.store('hwsort')||'cpu',reqN=0;
var DEFS=[{k:'cpu',c:[HUE.cpu],n:'CPU',s:['cpu'],max:100,f:function(v){return unit(n0(v),'%')}},{k:'cores'},
{k:'gpu',c:[HUE.gpu],n:'GPU',s:['gpu'],max:100,f:function(v){return unit(n0(v),'%')}},{k:'pw',n:T('功耗'),s:['sysW','gpuW'],c:[ORANGE,HUE.gpu],l:[T('整机'),'GPU'],base:10,f:function(v){return unit(n1(v),'W')}},
{k:'mem',c:[HUE.mem],n:T('内存'),s:['mem'],max:100,f:function(v){return unit(n0(v),'%')}},{k:'hot',c:[HUE.hot],n:T('芯片温度'),s:['hot'],min:30,max:110,f:function(v){return unit(n0(v),'°C')}},
{k:'net',n:T('网络'),s:['nin','nout'],l:[T('下行'),T('上行')],base:102400,f:function(v){var r=rate(v);return unit(r[0],r[1])}},{k:'dsk',n:T('磁盘'),s:['dr','dw'],l:[T('读'),T('写')],base:102400,f:function(v){var r=rate(v);return unit(r[0],r[1])}}];
if(charts){charts.innerHTML=DEFS.map(function(d){if(d.k==='cores')return '<section class="chart" id="cores"><div class="ch-hd"><h2>'+T('核心')+'</h2></div><div class="cores"></div></section>';
return '<section class="chart" data-c="'+d.k+'"><div class="ch-hd"><h2>'+d.n+'</h2><small></small><span class="sp"></span>'+d.s.map(function(_,i){return '<div class="rd">'+(d.l?'<span><i style="background:'+(d.c||[BLUE,ORANGE])[i]+'"></i>'+d.l[i]+'</span>':'')+'<b>—</b></div>'}).join('')+'</div><div class="cvs"><canvas tabindex="0" role="img" aria-label="'+T('{0}曲线',d.n)+'"></canvas><em class="ymax"></em></div><div class="xax"><span></span><span></span></div>'+(d.k==='mem'?'<div class="stackbar"></div><div class="stackkey"></div>':'')+'</section>'}).join('');
charts.addEventListener('pointermove',function(e){var c=e.target.closest('canvas');if(!c||!data)return;var r=c.getBoundingClientRect(),w=win(),t=w[0]+(e.clientX-r.left)/r.width*(w[1]-w[0]),best=null;
data.rows.forEach(function(x){if(!best||Math.abs(x.t-t)<Math.abs(best.t-t))best=x});hover=best&&Math.abs(best.t-t)<data.step*3?best:null;drawCharts()});
charts.addEventListener('pointerleave',function(){hover=null;drawCharts()});
charts.addEventListener('keydown',function(e){if(!data||e.key!=='ArrowLeft'&&e.key!=='ArrowRight')return;e.preventDefault();var i=hover?data.rows.indexOf(hover):data.rows.length-1;hover=data.rows[Math.max(0,Math.min(data.rows.length-1,i+(e.key==='ArrowLeft'?-1:1)))];drawCharts()});
charts.addEventListener('focusout',function(){hover=null;drawCharts()});
$('#hwrange').addEventListener('click',function(e){var b=e.target.closest('[data-r]');if(b){range=b.dataset.r;M.store('hwr',range);M.urlSet('r',range);hover=null;load()}});
$('#ptable').addEventListener('click',function(e){var b=e.target.closest('[data-sort]');if(b){sortBy=b.dataset.sort;M.store('hwsort',sortBy);drawProcs()}});
window.addEventListener('resize',drawCharts);load();loadPeaks();loadPower();setInterval(function(){if(!document.hidden)loadPower()},60000);
setInterval(function(){if(!document.hidden&&range!=='live')load()},20000);setInterval(function(){if(!document.hidden)loadPeaks()},20000)}
// 曲线下面的时刻：起点、三个中间点、现在
function axis(box,t0,t1,rng){var o='';for(var i=0;i<4;i++){var t=t0+(t1-t0)*i/4;o+='<span>'+(rng!=='7d'&&rng!=='90d'||t1-t0<86400?M.hm(t):t1-t0<345600?M.md(t)+' '+M.hm(t):M.md(t))+'</span>'}o+='<span>'+T('现在')+'</span>';if(box.innerHTML!==o)box.innerHTML=o}
window.mcAxis=axis;
// 7 天、90 天的记录还不到一半长时，从有记录的那天画起，不留一大片空白
function win(){var n=data.rows.length,t1=Math.max(n?data.rows[n-1].t:0,Date.now()/1000-(skew||0)-data.step),t0=t1-data.span;if(n&&data.span>86400&&t1-data.rows[0].t<data.span/2)t0=Math.min(data.rows[0].t,t1-21600);return [t0,t1]}
function load(){var n=++reqN;$$('#hwrange button').forEach(function(b){b.classList.toggle('on',b.dataset.r===range)});
M.getJSON('/api/metrics?r='+range).then(function(j){if(n!==reqN)return;data=j;drawCharts()}).catch(function(e){if(n===reqN&&!data)$('#hwsub').textContent=T('读取失败：{0}',e.message)})}
function stamp(t){return data.range==='live'?M.hms(t):data.range==='7d'||data.range==='90d'?M.md(t)+' '+M.hm(t):M.hm(t)}
function drawCharts(){if(!charts||!data)return;var w=win(),rows=data.rows,live=data.range==='live';
DEFS.forEach(function(d){if(d.k==='cores')return;var box=$('[data-c="'+d.k+'"]',charts),idx=d.s.map(function(k){return K[k]}),max=d.max;
if(!max){var m=0;rows.forEach(function(r){idx.forEach(function(i,n){m=Math.max(m,live||n?r.a[i]:r.m[i])})});max=d.base>1000?nice(m/1024,10)*1024:nice(m,d.base)}
plot($('canvas',box),rows,{t0:w[0],t1:w[1],min:d.min||0,max:max,step:data.step,grid:true,area:true,band:!live,hover:hover,dot:hover?0:1,pad:4,s:idx.map(function(i,n){return [i,(d.c||[BLUE,ORANGE])[n]]})});
var cur=hover?hover.a:now?vals(now):null;$$('.rd b',box).forEach(function(b,i){b.innerHTML=cur?d.f(cur[idx[i]]):'—'});
$('.ymax',box).innerHTML=d.f(max);
var sm=$('small',box);sm.textContent=hover?stamp(hover.t)+(live||d.s.length>1?'':' · '+T('最高 {0}',d.f(hover.m[idx[0]]).replace(/<\/?i>/g,''))):subOf(d.k);
axis($('.xax',box),w[0],w[1],data.range)})}
function subOf(k){if(!now)return '';if(k==='cpu')return T('1 分钟平均 · 负载 {0}',now.load.toFixed(2));if(k==='gpu')return [T('1 分钟平均'),gpuSub()].filter(Boolean).join(' · ');if(k==='pw')return T('1 分钟平均');
if(k==='mem')return press()[0]?T('余量{0}',press()[0]):'';if(k==='dsk')return now.ssd<0?'':T('固态硬盘 {0} °C',n0(now.ssd));if(k==='hot')return [heat()[0],now.fan<0?'':T('风扇 {0} 转',n0(now.fan))].filter(Boolean).join(' · ');return ''}
function drawHw(){if(!charts||!now)return;
$('#hwsub').textContent=sys?[sys.chip,T('{0} 核',sys.cores),sys.memGB+' GB',sys.disk<0?'':T('磁盘剩 {0} / {1} GB',n0(sys.diskFree),n0(sys.diskTotal))].filter(Boolean).join(' · '):'';
var gs=coreGroups(),box=$('#cores .cores'),sig=gs.map(function(g){return g.name+g.ids}).join();
if(box.sig!==sig){box.sig=sig;box.innerHTML=gs.map(function(g){return '<div class="cg" style="flex:'+g.ids.length+'"><div class="cbars">'+g.ids.map(function(i){return '<div class="cb" title="'+T('核心 {0}',i)+'"><i data-i="'+i+'"></i></div>'}).join('')+'</div><span>'+g.name+'<b></b></span></div>'}).join('')}
$$('[data-i]',box).forEach(function(e){e.style.setProperty('--v',Math.max(raw.cores[e.dataset.i]||0,1.5)+'%')});$$('.cg b',box).forEach(function(b,i){b.textContent=n0(avg(gs[i].ids))+'%'});
var parts=[['App',now.app,'#12a594'],[T('系统'),now.wired,'#6fd3c4'],[T('压缩'),now.comp,'#0b6b60'],[T('缓存'),now.cached,'#3a3d45']],free=Math.max(now.total-now.app-now.wired-now.comp-now.cached,0);
$('.stackbar',charts).innerHTML=parts.map(function(p){return '<i style="flex:'+Math.max(p[1],.001)+';background:'+p[2]+'"></i>'}).join('')+'<i style="flex:'+Math.max(free,.001)+'"></i>';
$('.stackkey',charts).innerHTML=parts.map(function(p){return '<span><i style="background:'+p[2]+'"></i>'+p[0]+' <b>'+n1(p[1])+'</b></span>'}).join('')+'<span>'+T('空闲 {0}','<b>'+n1(free)+'</b>')+'</span><span>'+T('换出 {0} GB','<b>'+n1(now.swapU)+'</b>')+'</span>'}
function drawProcs(){var tb=$('#ptable tbody');if(!tb||!procs.length)return;$$('#ptable [data-sort]').forEach(function(b){b.classList.toggle('on',b.dataset.sort===sortBy)});
var a=procs.slice().sort(function(x,y){return y[sortBy]-x[sortBy]}).slice(0,16),cell=function(u,k,t){return '<td class="'+(k===sortBy?'on':'')+(u[k]<(k==='mb'?1:.1)?' z':'')+'">'+t+'</td>'};
tb.innerHTML=a.map(function(u){var s=u.id&&M.svc(u.id);return '<tr'+(s?' data-open="'+h(u.id)+'" tabindex="0" role="button"':'')+'><td>'+h(u.name)+(u.n>1?'<em>×'+u.n+'</em>':'')+(s?'<small>'+T('服务')+'</small>':'')+'</td>'+cell(u,'cpu',np(u.cpu)+'%')+cell(u,'gpu',np(u.gpu)+'%')+cell(u,'mb',M.mb(u.mb))+'</tr>'}).join('')}
function loadPeaks(){M.getJSON('/api/peaks').then(function(l){$('#peaklist').innerHTML=l.slice(0,30).map(function(p){var end=p.end||p.last,f=p.kind==='cpu'?function(u){return np(u.cpu)+'%'}:p.kind==='gpu'?function(u){return np(u.gpu)+'%'}:p.kind==='heat'?function(u){return np(u.cpu)+'%'}:function(u){return M.mb(u.mb)};
return '<div class="peak'+(p.end?'':' live')+'"><time>'+M.when(p.start)+'</time><div><b>'+h(p.name)+'</b><small>'+(p.end?T('持续 {0}',M.dur(end-p.start)):T('还在持续，已 {0}',M.dur(end-p.start)))+' · '+(p.kind==='disk'?T('最低 {0}',n0(p.max)+h(T(p.unit))):T('最高 {0}',n0(p.max)+h(T(p.unit))))+'</small></div><p>'+p.top.slice(0,3).map(function(u){return '<span>'+h(u.name)+' <b>'+f(u)+'</b></span>'}).join('')+'</p></div>'}).join('')||'<p class="mut none">'+T('暂无高峰记录')+'</p>'}).catch(function(e){$('#peaklist').innerHTML='<p class="mut">'+T('读取失败：{0}',h(e.message))+'</p>'})}
// 用电：今天、本月、照最近一周推算的每月；下面是 30 天的柱子
var power=null;
function kwh(v){return v<10?v.toFixed(2):v<100?v.toFixed(1):String(Math.round(v))}
function cash(v){var c=v*power.price;return power.unit+(c>=1000?Math.round(c).toLocaleString():c>=100?c.toFixed(0):c.toFixed(2))}
function loadPower(){M.getJSON('/api/energy').then(function(j){power=j;drawPower()}).catch(function(){})}
function drawPower(){var got=power.days.filter(function(d){return d.kwh>=0}),mx=Math.max.apply(null,got.map(function(d){return d.kwh}).concat(.001));$('#power').hidden=!got.length;if(!got.length)return;
$('#pwnote').textContent=T('整机，不含显示器和外接设备');$('#pwset').textContent=power.price?T('{0} / 度',power.unit+power.price):T('填电价，显示电费');
var cell=function(n,v){return '<div><span>'+n+'</span><b>'+(v<0?'—':kwh(v)+'<i>'+T('度')+'</i>')+'</b>'+(power.price&&v>=0?'<em>'+h(cash(v))+'</em>':'')+'</div>'};
$('#pwstat').innerHTML=cell(T('今天'),power.today)+cell(T('本月'),power.month)+cell(T('预计每月'),power.est);
$('#pwbars').innerHTML=power.days.map(function(d,i){var p=d.d.split('-'),t=T('{0}月{1}日',+p[1],+p[2])+' · '+(d.kwh<0?T('没有记录'):T('{0} 度',kwh(d.kwh))+(power.price?' · '+cash(d.kwh):'')+(d.hour<23.5&&i<power.days.length-1?' · '+T('只记录了 {0} 小时',n0(d.hour)):''));return '<i data-tip="'+h(t)+'" title="'+h(t)+'"'+(d.kwh<0?' class="no"':'')+'><u style="height:'+(d.kwh<0?0:Math.max(d.kwh*100/mx,2))+'%"></u></i>'}).join('');
$('#pwbars').setAttribute('aria-label',T('最近 30 天每天用电，最高 {0} 度',kwh(mx)));$('#pwax').innerHTML='<span>'+T('{0} 天前',30)+'</span><span>'+T('今天')+'</span>'}
var pb=$('#pwbars');if(pb){pb.addEventListener('pointerover',function(e){var i=e.target.closest('[data-tip]');if(i)$('#pwnote').textContent=i.dataset.tip});pb.addEventListener('pointerleave',function(){$('#pwnote').textContent=T('整机，不含显示器和外接设备')})}
var sm=$('#sysmute');function drawMute(){if(!sm)return;var s=M.state(),u=s&&s.muted;sm.textContent=u?T('整机告警已静音到 {0} · 恢复告警',M.when(u)):T('静音整机告警')}
if(sm)sm.onclick=function(){var s=M.state();M.mute('sys',T('整机'),s&&s.muted)};

/* ---------- 连接 ---------- */
var es=null,polled=0,want=0,seen=0;
function soon(){if(want)return;want=setTimeout(function(){want=0;polled=Date.now();M.poll();setTimeout(drawMute,1500)},Math.max(800,3000-(Date.now()-polled)))} // 状态变了就去取，但最多 3 秒一次
// 数字每 5 秒换一次：CPU、GPU、功耗是 1 分钟平均，其他是这 5 秒的平均；芯片、柱子和曲线照旧每秒动
var raw=null,pend=[],textAt=0;
function mean(a){var last=a[a.length-1],o={};Object.keys(last).forEach(function(k){var v=last[k];if(k==='cores')o[k]=v.map(function(_,i){return a.reduce(function(s,x){return s+(x.cores[i]||0)},0)/a.length});
else if(typeof v!=='number'||v<0||k==='t'||k==='press'||k==='thermal'||k==='total')o[k]=v;else{var n=0,t=0;a.forEach(function(x){if(x[k]>=0){t+=x[k];n++}});o[k]=t/n}});return o}
// 平均值由服务器算好带来，刚打开页面就是准的
function calm(a){var o=mean(a),m=o.avg;if(m){o.cpu=m.cpu;o.gpu=m.gpu;o.sysW=m.sysW;if('gpuW' in o)o.gpuW=m.gpuW;if(m.cores.length)o.cores=m.cores;o.swing=m.swing}return o}
function push(l){raw=l;pend.push(l);var due=!now||l.t-textAt>=4900||l.t<textAt;if(due){now=calm(pend);pend=[];textAt=l.t}seen=Date.now();var s=Date.now()/1000-l.t/1000;skew=skew===null?s:skew+(s-skew)*.1;
buf.push({t:l.t/1000,a:vals(l)});if(buf.length>200)buf.splice(0,buf.length-200);
if(data&&data.range==='live'){var a=vals(l);data.rows.push({t:l.t/1000,a:a,m:a});if(data.rows.length>620)data.rows.shift()}
M.setStale(false);if(!past){if(!cur&&window.mcChip)mcChip.set(raw,sys);if(due&&!cur)drawTiles();if(tiles.length){checkOff();drawSparks()}}drawHw();drawCharts()}
var full=!!(tiles.length||charts||$('#svc')),pAt=0;
// 进程占用服务器已经按 1 分钟平均好了，6 秒换一次，排名不会来回跳
function addProcs(p){if(pAt&&Date.now()-pAt<5500)return;pAt=Date.now();procs=p;drawWho();drawProcs()}
function open(){if(es||document.hidden)return;es=new EventSource('/api/live'+(full?'':'?lite=1'));
es.addEventListener('init',function(e){if(!full)return;var j=JSON.parse(e.data);sys=j.sys;procs=j.procs;buf=j.hist.rows.map(function(r){return {t:r.t+1,a:r.a}});skew=null;(j.devs||[]).forEach(addDev);if(!fixed&&cur&&!landed&&!urlDev&&offline(devs[cur]))cur='';landed=true;drawDevs();M.home();if(window.mcDay)mcDay.dev(cur);if(charts&&range==='live')load();if(j.live.t)push(j.live);drawWho();drawProcs();drawMute()});
es.addEventListener('s',function(e){push(JSON.parse(e.data))});
es.addEventListener('p',function(e){addProcs(JSON.parse(e.data))});
es.addEventListener('d',function(e){addDev(JSON.parse(e.data))});
es.addEventListener('u',function(e){if(window.mcSvc)mcSvc.usage(JSON.parse(e.data))});
es.addEventListener('c',soon);
es.onerror=function(){if(es&&es.readyState===2){close();setTimeout(open,4000)}}}
function close(){if(es){es.close();es=null}}
document.addEventListener('visibilitychange',function(){if(document.hidden)close();else{seen=Date.now();open()}});
setInterval(function(){if(full&&!document.hidden&&Date.now()-seen>6000)M.setStale(true)},2000);
window.addEventListener('pagehide',close);window.addEventListener('pageshow',function(e){if(e.persisted)open()});
seen=Date.now();open();
})();
