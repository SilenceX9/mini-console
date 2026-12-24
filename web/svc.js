// 通用服务页 /s/<id>：没有专属页面的服务都用它。没数据的块不显示，不留空框。
(function(){
var M=window.mc,root=document.querySelector('#svc');if(!M||!root)return;
var h=M.h,home=root.dataset.id,id=home,qr=null,rng=M.urlGet('r',/^(1h|24h|7d)$/)||M.store('svcr')||'24h',d=null,err='',hover=null,acc=[],calm=null,calmAt=0,reqN=0;
function $(s,r){return (r||document).querySelector(s)}
function n0(v){return v<0?'—':v<10&&v>0?v.toFixed(1):String(Math.round(v))}
function unit(v,u){return v+'<i>'+u+'</i>'}
function mem(v){return v<0?'—':v>=1024?unit((v/1024).toFixed(1),'GB'):unit(String(Math.round(v)),'MB')}
function secs(v){return v<1000?unit(String(v),'ms'):v<60000?unit((v/1000).toFixed(1),T('秒')):v<3600000?unit((v/60000).toFixed(1),T('分钟')):unit((v/3600000).toFixed(1),T('小时'))}
function plain(s){return s.replace(/<i>%/g,'%').replace(/<i>/g,' ').replace(/<\/i>/g,'')}
function put(e,html){if(e.was!==html){e.was=html;e.innerHTML=html}}
function pct(v){return unit(n0(v),'%')}
var DEFS=[{k:'cpu',n:'CPU',i:0,c:'#3f8ef5',base:5,f:pct},{k:'gpu',n:'GPU',i:1,c:'#c44fd0',base:10,f:pct},{k:'mem',n:T('内存'),i:2,c:'#12a594',base:64,f:mem},{k:'took',n:'',i:0,c:'#4b93f0',base:10,f:secs}];
function nice(v,base){v*=1.1;if(v<=base)return base;var p=base;while(p<v){if(p*2>=v)return p*2;if(p*5>=v)return p*5;p*=10}return p}

// 每张图要画的点；空数组 = 不显示这张
function rowsOf(c){if(c.k==='took')return d.lat.map(function(p,i){return {t:i,at:p.t,a:[p.ok&&p.ms>0?p.ms:-1]}});
return d.load.rows.map(function(r){return {t:r[0],at:r[0],a:[r[1],r[2],r[3]]}})}
function curOf(c){var u=calm||d.now;return c.k==='took'?(function(l){for(var i=l.length-1;i>=0;i--)if(l[i].ok&&l[i].ms>0)return l[i].ms;return -1})(d.lat):u?[u.cpu,u.gpu,u.mb][c.i]:-1}
function shown(c){var v=rowsOf(c).map(function(r){return r.a[c.i]}).concat(curOf(c));return c.k==='gpu'?v.some(function(x){return x>=.5}):c.k==='took'?v.filter(function(x){return x>=0}).length>2:v.some(function(x){return x>=0})}
function drawCharts(){if(!d)return;var s=M.svc(id),list=DEFS.filter(shown),box=$('#svcharts'),sig=list.map(function(c){return c.k}).join();
if(box.sig!==sig){box.sig=sig;box.dataset.n=list.length;box.hidden=!list.length;box.innerHTML=list.map(function(c){return '<section class="chart" data-c="'+c.k+'"><div class="ch-hd"><h2></h2><small></small><span class="sp"></span><div class="rd"><b></b></div></div><div class="cvs"><canvas tabindex="0" role="img"></canvas><em class="ymax"></em></div><div class="xax"><span></span><span></span></div></section>'}).join('')}
$('#svrange').hidden=!list.some(function(c){return c.k!=='took'});
$('#svnoload').hidden=!d.ext||list.some(function(c){return c.k!=='took'});
list.forEach(function(c){var e=$('[data-c="'+c.k+'"]',box),took=c.k==='took',rows=rowsOf(c),now=Date.now()/1000,t0=took?0:now-d.load.span,t1=took?Math.max(rows.length-1,1):now,hv=hover&&hover.k===c.k?hover.r:null,
vals=rows.map(function(r){return r.a[c.i]}).filter(function(v){return v>=0}),hi=vals.length?Math.max.apply(null,vals):0,cur=hv?hv.a[c.i]:curOf(c);
var name=took?(T(d.how)===T('服务自行上报')?T('每次用时'):T('延迟')):c.n;$('h2',e).textContent=name;$('canvas',e).setAttribute('aria-label',T('{0}曲线',name));
put($('.rd b',e),cur>=0?c.f(cur):took?T('失败'):d.took?'<i>'+T('未在执行')+'</i>':'—');
$('small',e).textContent=hv?M.when(hv.at):[!took&&c.k!=='mem'&&!d.said?T('1 分钟平均'):'',hi?T('最高 {0}',plain(c.f(hi))):'',d.said&&!took?(d.took?T('上次执行'):T('服务自行上报')):''].filter(Boolean).join(' · ');
var top=hv?hi:Math.max(hi,cur),max=nice(top,c.base);if(c.f===pct)max=Math.min(max,100);if(c.f===mem)for(max=c.base;max<top*1.05;)max*=2;put($('.ymax',e),c.f(max));
window.mcPlot($('canvas',e),rows,{t0:t0,t1:t1,min:0,max:max,step:took?1:d.load.step,grid:true,area:true,hover:hv,dot:hv?0:1,pad:4,s:[[c.i,c.c]]});
if(took)$('.xax',e).innerHTML='<span>'+T('最近 {0} 次',rows.length)+'</span><span>'+T('最新')+'</span>';else mcAxis($('.xax',e),t0,t1,rng)})}

// 同一个软件的几个服务：上面一排卡片切换，下面是选中那个的详情
function parts(fam){var box=$('#svparts');box.hidden=fam.length<2;if(fam.length>1)put(box,fam.map(function(x){var l=M.look(x);return '<button type="button" data-part="'+h(x.id)+'" class="'+(x.id===id?'on':'')+'" aria-pressed="'+(x.id===id)+'"><i class="dot '+x.status+'"></i><b>'+h(x.name)+'</b><small>'+(x.status==='ok'?h(l[1])+' · '+T('24 小时 {0}',h(x.up||'—')):h(l[1]))+'</small></button>'}).join(''));
if(window.mcPriv&&mcPriv.part)mcPriv.part(id,M)}
function pick(x){if(x===id)return;id=x;d=null;err='';calm=null;acc=[];hover=null;$('#svcharts').hidden=true;M.urlSet('p',x===home?'':x);draw();load()}
$('#svparts').onclick=function(e){var b=e.target.closest('[data-part]');if(b)pick(b.dataset.part)};
function draw(){var s=M.svc(id);if(!s)return;
var st=s.running?['run',T('执行中')]:M.look(s);
var fam=M.state().svcs.filter(function(x){return x.id===home||x.fam===home}).sort(function(a,b){return (a.id===home?0:1)-(b.id===home?0:1)});parts(fam);
put($('#svttl'),h(fam.length>1?M.svc(home).famName:s.name)+'<span class="pill '+st[0]+'">'+st[1]+'</span>');
put($('#svact'),M.acts(s,true));
if(!d){put($('#svsub'),err?T('读取失败：{0}',h(err)):h(T(s.area)));return}
var up=d.started?M.state().now-d.started:0;
put($('#svsub'),[T(s.area),d.version,s.running?'':up>0?T('已运行 {0}',M.dur(up)):'',d.last?T('上次上报 {0}',M.when(d.last)):'',d.procs>1?T('{0} 个进程',d.procs):''].filter(Boolean).map(h).join(' · '));
var b='';if(s.running)b+='<div class="banner run"><span>'+T('{0} 开始 · 已执行 {1}',M.when(s.running),M.dur(M.state().now-s.running))+(d.progress===undefined?'':' · '+Math.round(d.progress)+'%')+'</span>'+(d.progress===undefined?'':'<i><u style="width:'+d.progress+'%"></u></i>')+'</div>';
if(s.status==='bad')b+='<div class="banner">'+(s.since?T('{0}（{1} 起）',h(s.detail),M.when(s.since)):h(s.detail))+'</div>';else if(s.sleep)b+='<div class="banner sleep">'+h(s.sleep)+'</div>';else if(s.status==='warn')b+='<div class="banner warn">'+h(s.said?s.detail||T('服务上报为不稳定'):T('当前正常，但最近 40 次检查中有失败'))+'</div>';
if(s.muted)b+='<div class="banner sleep">'+T('告警已静音，到 {0}',M.when(s.muted))+'</div>';
if(!s.running&&d.progress!==undefined)b+='<div class="banner run"><span>'+T('进度 {0}%',Math.round(d.progress))+'</span><i><u style="width:'+d.progress+'%"></u></i></div>';
put($('#svban'),b);
var ms=s.metrics||[];$('#svmet').hidden=!ms.length;put($('#svmet .metrics'),ms.map(function(m){return '<div><span>'+h(m.name)+'</span><b>'+M.mval(m)+'</b>'+(m.hist&&m.hist.length>2?M.mspark(m.hist):'')+'</div>'}).join(''));
put($('#svup'),'<div class="stat two"><div><span>'+T('24 小时可用率')+'</span><b>'+h(d.up24)+'</b></div><div><span>'+T('7 天可用率')+'</span><b>'+h(d.up7)+'</b></div></div><div class="viz"><div class="viz-hd"><span>'+T('最近 40 次检查')+'</span></div><div class="bars recent">'+s.bars.map(function(x){return '<u class="'+x.c+'" data-t="'+h(x.t)+'" title="'+h(x.t)+'"></u>'}).join('')+'</div><div class="tip">'+T('指向或点色条看时间和原因')+'</div></div><div class="viz"><div class="viz-hd"><span>'+T('近 7 天')+'</span></div>'+M.heat(d.hours)+'</div>');
var ev=d.events.slice(0,10),seen={};ev.forEach(function(e){if(e.type==='down')seen[e.t]=1});
put($('#svev'),(ev.length?'<ul class="events">'+ev.map(function(e){return '<li class="'+h(e.type)+'">'+M.eventHTML(e)+'</li>'}).join('')+'</ul>':'')+(d.fails.length?'<h3>'+T('最近失败')+'</h3><ul class="flist">'+d.fails.slice(0,8).map(function(f){return '<li><time>'+M.when(f.t)+'</time><span>'+h(f.err||T('失败'))+'</span></li>'}).join('')+'</ul>':'')||'<p class="mut none">'+T('暂无记录')+'</p>');
put($('#svinfo'),[[T('说明'),d.note],[T('检查方式'),d.every?T('{0}，约每 {1}一次',T(d.how),M.dur(d.every)):T(d.how)],[/^docker:/.test(d.label||'')?T('容器'):'launchd',(d.label||'').replace(/^docker:/,'')],[T('接入 ID'),d.ext?id:'']].filter(function(x){return x[1]}).map(function(x){return '<div><dt>'+x[0]+'</dt><dd>'+h(x[1])+'</dd></div>'}).join(''));
drawCharts()}
function load(){var n=++reqN;M.getJSON('/api/detail?id='+encodeURIComponent(id)+'&r='+rng).then(function(j){if(n!==reqN)return;d=j;err='';draw()}).catch(function(e){if(n!==reqN)return;err=e.message;draw()});
[].forEach.call($('#svrange').children,function(b){b.classList.toggle('on',b.dataset.r===rng)})}
$('#svrange').onclick=function(e){var b=e.target.closest('[data-r]');if(b){rng=b.dataset.r;M.store('svcr',rng);M.urlSet('r',rng);load()}};
var box=$('#svcharts');
box.addEventListener('pointermove',function(e){var c=e.target.closest('canvas');if(!c||!d)return;var k=c.closest('.chart').dataset.c,def=DEFS.filter(function(x){return x.k===k})[0],rows=rowsOf(def),r=c.getBoundingClientRect(),f=(e.clientX-r.left)/r.width,now=Date.now()/1000,t=k==='took'?f*(rows.length-1):now-d.load.span*(1-f),best=null;
rows.forEach(function(x){if(!best||Math.abs(x.t-t)<Math.abs(best.t-t))best=x});hover=best&&(k==='took'||Math.abs(best.t-t)<d.load.step*3)?{k:k,r:best}:null;drawCharts()});
box.addEventListener('pointerleave',function(){hover=null;drawCharts()});
window.addEventListener('resize',drawCharts);
// 实时负载两秒来一次，攒 6 秒取平均再换数字，免得一直跳
window.mcSvc={draw:draw,usage:function(m){acc.push(m[id]||null);if(calmAt&&Date.now()-calmAt<5500)return;calmAt=Date.now();var a=acc.filter(Boolean);acc=[];
if(!a.length){if(calm){calm=null;if(d)d.now=null}}else{var av=function(k){return a.reduce(function(s,x){return s+x[k]},0)/a.length};calm={cpu:av('cpu'),gpu:av('gpu'),mb:av('mb')}}if(!hover)drawCharts()}};
window.cnReload=function(){location.href='/'};
id=M.urlGet('p',/^[\w-]+$/)||id;
load();setInterval(function(){if(!document.hidden)load()},15000);
})();
