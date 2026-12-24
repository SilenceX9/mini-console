// 在线演示：没有服务器，拦下页面的请求，用导出时造的数据回答；时间整体挪到现在，实时读数在浏览器里生成。
(function(){
var D=window.DEMO,zh=window.LANG==='zh',real=window.fetch.bind(window),shift=Math.floor(Date.now()/1000)-D.at,days=0;
(function(){var a=new Date(D.at*1000),b=new Date();a.setHours(12,0,0,0);b.setHours(12,0,0,0);days=Math.round((b-a)/864e5)})();
function say(en,cn){return zh?cn:en}
function pad(n){return (n<10?'0':'')+n}
// 导出那一刻前后 100 天内的数字都当时间，秒和毫秒两种；文字里的「12-24 10:00」和日期也一起挪
function num(v){if(Math.abs(v-D.at)<864e4)return v+shift;if(Math.abs(v-D.at*1e3)<864e7)return v+shift*1e3;return v}
var year=new Date(D.at*1000).getFullYear();
function str(s){if(!/\d\d-\d\d/.test(s))return s;
if(/^\d{4}-\d\d-\d\d$/.test(s)){var d=new Date(s+'T12:00:00');d.setDate(d.getDate()+days);return d.getFullYear()+'-'+pad(d.getMonth()+1)+'-'+pad(d.getDate())}
return s.replace(/(\d\d)-(\d\d) (\d\d):(\d\d)(:\d\d)?/g,function(m,a,b,c,e,f){var t=new Date(year,a-1,+b,+c,+e);if(t/1e3>D.at+86400)t.setFullYear(year-1);t=new Date(+t+shift*1e3);return pad(t.getMonth()+1)+'-'+pad(t.getDate())+' '+pad(t.getHours())+':'+pad(t.getMinutes())+(f||'')})}
function move(v){if(typeof v==='number')return num(v);if(typeof v==='string')return str(v);if(Array.isArray(v))return v.map(move);if(v&&typeof v==='object'){var o={};for(var k in v)o[k]=move(v[k]);return o}return v}
function file(u){return D.base+'/data/'+u.replace(/[^A-Za-z0-9_-]+/g,'.').replace(/^\.+|\.+$/g,'')+'.json'}
function load(u){return real(file(u)).then(function(r){if(!r.ok)throw new Error('HTTP '+r.status);return r.json()}).then(move)}
function keep(k,v){try{if(v===undefined)return JSON.parse(sessionStorage.getItem('demo.'+k));sessionStorage.setItem('demo.'+k,JSON.stringify(v))}catch(e){return null}}
var now=function(){return Math.floor(Date.now()/1000)};

/* ---------- 演示里能改的：哪个服务断着、事件、静音、移除、电价 ---------- */
var down=keep('down'),log=keep('log')||[],muted=keep('muted')||{},gone=keep('gone')||{},price=keep('price');
var WHY=say('Connection refused','对方拒绝连接');
function ev(id,name,type,x){log.unshift(Object.assign({seq:1e6+log.length,t:now(),id:id,name:name,type:type},x));keep('log',log)}
function patch(s){s.now=now();s.svcs=s.svcs.filter(function(x){return !gone[x.id]});s.events=log.concat(s.events);s.muted=muted.sys||0;
s.svcs.forEach(function(x){if(muted[x.id])x.muted=muted[x.id];if(down&&x.id===down.id){x.status='bad';x.detail=WHY;x.since=down.t;x.lat='';x.bars=x.bars.slice(2).concat([{c:'r',t:WHY},{c:'r',t:WHY}])}});return s}
function patchDay(d,q){if(q)return d;log.forEach(function(e){if(e.type==='up')d.downs.push({id:e.id,name:e.name,start:e.t-e.dur,end:e.t,msg:WHY});if(e.type==='restart')d.restarts.push({t:e.t,id:e.id,name:e.name})});if(down)d.downs.push({id:down.id,name:down.name,start:down.t,end:0,msg:WHY});return d}
function wait(ms,v){return new Promise(function(r){setTimeout(function(){r(v)},ms)})}
function find(f){return load('/api/state').then(function(s){return s.svcs.filter(f)[0]})}
var LOGS=['GET /health 200','request completed in 12 ms','cache refreshed','connection opened','connection closed','GET /api/items 200','worker idle'];
function fakeLog(name){var o=[],t=Date.now();for(var i=80;i>=0;i--){var d=new Date(t-i*47e3);o.push(d.toISOString().slice(0,19).replace('T',' ')+(i===31?' ERROR upstream timed out, retrying':' INFO  '+LOGS[(i*7+name.length)%LOGS.length]))}return o.join('\n')}
var no=say('Not available in the demo','演示里不能用这个');

function answer(path,q,body){var g=function(k){return body?body.get(k):null};
switch(path){
case '/api/state':return load(path).then(patch);
case '/api/day':return load(path+q).then(function(d){return patchDay(d,q)});
case '/api/energy':return load(path).then(function(d){if(price){d.price=+price[0]||0;d.unit=price[1]}return d});
case '/api/settings':return load(path).then(function(d){if(price){d.power.price=+price[0]||0;d.power.unit=price[1]}return d});
case '/api/ext':return load(path).then(function(d){(Array.isArray(d)?[d]:Object.keys(d).map(function(k){return d[k]})).forEach(function(l){if(Array.isArray(l))for(var i=l.length;i--;)if(l[i]&&gone[l[i].id])l.splice(i,1)});return d});
case '/api/metrics':return load(path+q).then(function(d){if(d.range!=='live')return d;return begin.then(function(){d.rows=rows.slice();return d})});
case '/api/log':return find(function(s){return s.label===new URLSearchParams(q).get('label')}).then(function(s){return {name:s?s.name:'',text:fakeLog(s?s.name:''),stream:'out',hasErr:false}});
case '/restart':return find(function(s){return s.label===g('label')}).then(function(s){return wait(3600,s)}).then(function(s){ev(s.id,s.name,'restart',{msg:say('OK after 4 s','4 秒后正常')});
if(down&&down.id===s.id){ev(s.id,s.name,'up',{dur:Math.max(now()-down.t,1)});down=null;keep('down',null);bar()}return {state:'recovered',sec:4,msg:''}});
case '/check':return wait(500,down&&down.id===g('id')?{state:'bad',ms:0,msg:WHY}:{state:'ok',ms:7,msg:''});
case '/mute':var n=+g('hours');if(n)muted[g('id')]=now()+n*3600;else delete muted[g('id')];keep('muted',muted);return wait(150,{ok:true});
case '/ext/delete':gone[g('id')]=1;keep('gone',gone);return wait(200,{ok:true});
case '/ext/token':case '/settings/token':return wait(100,{token:'demo-token'});
case '/settings/power':price=[g('price'),g('unit')];keep('price',price);return wait(200,{ok:true});
case '/settings/lang':var l=D.langs.filter(function(x){return x.code===g('lang')})[0];if(l)setTimeout(function(){location.href=l.url+'settings/'},50);return wait(3e4,{ok:true});
case '/api/query':var q1=g('q'),src=['wikipedia','github','stackoverflow'],w1=[say('{q}: an overview','{q}：概览'),say('Getting started with {q}','{q} 入门'),say('{q} on Apple Silicon','在 Apple 芯片上用 {q}'),say('Common mistakes with {q}','{q} 常见问题'),say('awesome-{q}','awesome-{q}'),say('How {q} works','{q} 的原理'),say('{q} for home servers','家用服务器上的 {q}'),say('Release notes: {q}','{q} 更新说明')];
return wait(1500,{ms:1480,rows:w1.map(function(x,i){return {title:x.split('{q}').join(q1),link:'https://example.com/'+(i+1),open:true,detail:say('Sample result','示例结果'),group:src[i%3],time:now()-i*86400*3}})});
case '/cams/state':return load(path);
case '/api/traffic':return load('/traffic').then(function(l){return flows(l,new URLSearchParams(q))});
case '/mlx/run':return wait(1700,{text:say('This is a canned reply: the demo has no model behind it. On your Mac the answer comes from Ollama, mlx-vlm or any OpenAI-compatible server.','这是一条预设回答，演示后面没有模型。装到你的 Mac 上后，由 Ollama、mlx-vlm 或任何兼容 OpenAI 的服务来回答。'),tokens:42,model:'qwen3:8b'});
}
if(path.indexOf('/settings/')===0||path.indexOf('/ext/')===0||path.indexOf('/subs/')===0||path.indexOf('/cams/')===0)return wait(300,{ok:false,msg:no,error:no});
return load(path+q)}
window.fetch=function(u,o){var a=new URL(typeof u==='string'?u:u.url,location.href);if(a.origin!==location.origin)return real(u,o);
var p=a.pathname;if(p.indexOf(D.base)===0)p=p.slice(D.base.length);if(p==='/cams/snap')return new Promise(function(r){scene(a.searchParams.get('src'),0).toBlob(function(b){r(new Response(b,{headers:{'X-Shot-Unix':String(now()-900)}}))},'image/jpeg',.85)});if(p==='/api/nav')return Promise.resolve(new Response('',{status:404}));
return answer(p,a.search,o&&o.body).then(function(j){return new Response(JSON.stringify(j),{status:200,headers:{'Content-Type':'application/json'}})},function(){return new Response('{}',{status:404})})};

/* ---------- 流量：原始记录在这里现算，和 page_traffic.go 的 trafficFor 同一套口径 ---------- */
function size(b){return b>=1<<30?(b/(1<<30)).toFixed(b>=100*(1<<30)?0:1)+' GB':b>=1<<20?Math.round(b/(1<<20))+' MB':b>=1024?Math.round(b/1024)+' KB':b+' B'}
function rank(m,n){var l=Object.keys(m).filter(function(k){return m[k]>0}).sort(function(a,b){return m[b]-m[a]}),s=l.reduce(function(a,k){return a+m[k]},0);return l.slice(0,n).map(function(k){return {key:k,label:k,known:true,total:size(m[k]),pct:Math.floor(m[k]*100/m[l[0]]),share:Math.floor(m[k]*100/s)}})}
function flows(l,q){var src=q.get('src'),sub=q.get('sub'),g=q.get('group')==='1',date=q.get('date')||l[l.length-1].date,subs={},devs={},hosts={},direct={},up=0,down=0,conns=0,all=0,ds=0;
function inc(m,k,b){m[k]=(m[k]||0)+b}
(l.filter(function(d){return d.date===date})[0]||{rows:[]}).rows.forEach(function(r){var u=+r[4],d=+r[5],b=u+d,h=r[g?2:1];if(r[0]==='DIRECT'){if(!src||r[3]===src){inc(direct,h,b);ds+=b}return}all+=b;inc(subs,r[0],b);inc(devs,r[3],b);if(src&&r[3]!==src||sub&&r[0]!==sub)return;up+=u;down+=d;conns+=+r[6];inc(hosts,h,b)});
var n=l.map(function(d){return d.rows.reduce(function(a,r){return r[0]==='DIRECT'||src&&r[3]!==src||sub&&r[0]!==sub?a:a+ +r[4]+ +r[5]},0)}),top=Math.max.apply(null,n.concat(1));
return {date:date,total:size(up+down),up:size(up),down:size(down),conns:conns,all:size(all),subs:rank(subs,99),devs:rank(devs,30),hosts:rank(hosts,100),more:0,directTotal:ds?size(ds):'',direct:rank(direct,15),trend:l.map(function(d,i){return {date:d.date,total:size(n[i]),pct:Math.floor(n[i]*100/top)}})}}

/* ---------- 摄像头：现画一个场景当画面 ---------- */
function scene(id,t,c){var k=0,i;for(i=0;i<id.length;i++)k=(k*31+id.charCodeAt(i))%360;c=c||document.createElement('canvas');if(!c.width||c.width===300){c.width=960;c.height=540}var x=c.getContext('2d'),g=x.createLinearGradient(0,0,0,540);
g.addColorStop(0,'hsl('+k+',28%,20%)');g.addColorStop(.62,'hsl('+(k+30)+',30%,38%)');g.addColorStop(.63,'hsl('+(k+20)+',14%,24%)');g.addColorStop(1,'hsl('+(k+20)+',14%,13%)');x.fillStyle=g;x.fillRect(0,0,960,540);
for(i=0;i<7;i++){x.fillStyle='hsla('+(k+i*9)+',18%,'+(12+i%3*5)+'%,.95)';var w=70+(k*(i+3)%80),hh=90+(k*(i+5)%170);x.fillRect(i*145-20,335-hh,w,hh)}
var p=480+Math.sin(t/2600+k)*330;x.fillStyle='rgba(0,0,0,.3)';x.beginPath();x.ellipse(p,447,44,9,0,0,7);x.fill();x.fillStyle='hsl('+(k+190)+',45%,62%)';x.beginPath();x.roundRect(p-26,388,52,56,16);x.fill();x.beginPath();x.arc(p,366,19,0,7);x.fill();
x.fillStyle='rgba(255,255,255,.85)';x.font='20px ui-monospace,monospace';x.fillText(new Date().toLocaleString(),22,36);return c}
document.addEventListener('DOMContentLoaded',function(){if(!window.camPlay)return;window.camPlay=function(box,id,o){var c=document.createElement('canvas'),v=document.createElement('video'),run=true;v.muted=v.autoplay=v.playsInline=true;box.appendChild(v);
(function f(t){if(run){scene(id,t||0,c);requestAnimationFrame(f)}})(0);var w=setTimeout(function(){v.srcObject=c.captureStream(24);v.play().catch(function(){});o.on('live')},700);
return {video:v,stop:function(){run=false;clearTimeout(w);v.srcObject=null;v.remove()}}}});

/* ---------- 实时读数：大约 50 秒一轮，模型回答一次问题 ---------- */
var streams=[],init=null,live=null,win=[],tick=0;
function near(v,to,k){return v+(to-v)*k}
function r1(v){return Math.round(v*10)/10}
function step(){var l=live,c=tick++%50,busy=c>14&&c<34,j=Math.random;l=Object.assign({},l,{t:Date.now()});
l.gpu=r1(near(l.gpu,busy?88+j()*8:3+j()*4,.45));l.mem=r1(near(l.mem,busy?68:63,.08)+(j()-.5)*.2);l.hot=r1(near(l.hot,busy?62:47,.06));l.gpuW=r1(l.gpu*.16);
l.cores=l.cores.map(function(v,i){return r1(Math.min(near(v,busy?(i>5?48+j()*35:18+j()*22):4+j()*j()*46,.5),100))});l.cpu=r1(l.cores.reduce(function(a,b){return a+b})/l.cores.length);l.sysW=r1(4.2+l.gpuW+l.cpu*.16);
l.nin=Math.round(2e4+j()*3e5+(busy?2e5:0));l.nout=Math.round(1e4+j()*1.2e5);l.dr=Math.round(j()*4e5);l.dw=Math.round(j()*7e5);l.app=+(l.mem*.24-3.9).toFixed(2);l.load=+(1.2+l.cpu/16).toFixed(2);
l.units={bw:r1(4+l.gpu*.9),ane:[j()>.8?1.2:0,0],media:c>38&&c<47?2.4:.1,disp:[.6,0],tb:[0,0,0,0],pcie:.1};
win.push(l);if(win.length>60)win.shift();var m=function(k){return r1(win.reduce(function(a,b){return a+b[k]},0)/win.length)};
l.avg={cpu:m('cpu'),gpu:m('gpu'),gpuW:m('gpuW'),sysW:m('sysW'),cores:l.cores.map(function(_,i){return r1(win.reduce(function(a,b){return a+b.cores[i]},0)/win.length)})};live=l;return l}
function procs(){return init.procs.map(function(p){var u=Object.assign({},p),a=live.avg||live;if(u.id==='mlx'){u.gpu=r1(Math.max(a.gpu-3,0));u.cpu=r1(Math.max(a.cpu-9,.1));u.mb=5320}else u.cpu=r1(u.cpu*(.85+Math.random()*.3));return u})}
function dev(d){var l=d.live,j=Math.random;l=Object.assign({},l,{t:Date.now()});l.cores=l.cores.map(function(v){return r1(Math.min(Math.max(v+(j()-.5)*16,1),100))});l.cpu=r1(l.cores.reduce(function(a,b){return a+b})/l.cores.length);
if(l.gpu>=0)l.gpu=r1(Math.min(Math.max(l.gpu+(j()-.5)*6,2),99));l.nin=Math.round(j()*3e5);l.nout=Math.round(j()*1e5);l.avg=Object.assign({},l.avg,{cpu:near(l.avg.cpu,l.cpu,.05),gpu:near(l.avg.gpu,l.gpu,.05)});d.live=l;d.last=now();var o=Object.assign({},d);delete o.hist;return o}
function cast(n,v){streams.forEach(function(s){s._go(n,v)})}
function Source(u){var s=this,lite=/lite=1/.test(u);s.readyState=0;s._on={};s._go=function(n,v){if(lite&&n!=='c'&&n!=='init')return;(s._on[n]||[]).forEach(function(f){f({data:JSON.stringify(v)})})};
begin.then(function(){if(s.readyState===2)return;s.readyState=1;streams.push(s);s._go('init',lite?{}:Object.assign({},init,{live:live,procs:procs(),hist:Object.assign({},init.hist,{rows:rows.slice(-180)})}))})}
Source.prototype={addEventListener:function(n,f){(this._on[n]=this._on[n]||[]).push(f)},close:function(){this.readyState=2;var i=streams.indexOf(this);if(i>=0)streams.splice(i,1)}};
window.EventSource=Source;
var KEYS=['cpu','gpu','mem','hot','sysW','gpuW','nin','nout','dr','dw'],rows=[];
function row(l,t){var a=KEYS.map(function(k){return l[k]});rows.push({t:t,a:a,m:a});if(rows.length>600)rows.shift()}
var begin=load('/live').then(function(j){init=j;live=j.live;for(var i=0;i<60;i++)step();tick=0;var t0=now();for(i=600;i>0;i--)row(step(),t0-i);
setInterval(function(){if(document.hidden||!streams.length)return;var l=step();row(l,now());cast('s',l);if(tick%3===0){cast('p',procs());init.devs.forEach(function(d){cast('d',dev(d))})}},1000)});

var boot=document.getElementById('boot');if(boot)boot.textContent=JSON.stringify(patch(move(JSON.parse(boot.textContent))));

/* ---------- 底部的演示条 ---------- */
var box=document.createElement('div');box.className='demobar';document.body.appendChild(box);
function bar(){box.innerHTML='<span>'+say('Demo, sample data','演示，数据是造的')+'</span><button type="button">'+(down?say('Undo outage','撤销故障'):say('Break something','弄坏一个试试'))+'</button>'+(D.repo?'<a class="p" href="'+D.repo+'">'+say('Install','安装')+'</a>':'')}
box.onclick=function(e){if(!e.target.closest('button'))return;if(down){ev(down.id,down.name,'up',{dur:Math.max(now()-down.t,1)});down=null}else{down={id:'immich',name:'Immich',t:now()};ev(down.id,down.name,'down',{msg:WHY})}keep('down',down);bar();cast('c',1)};
bar();
})();
