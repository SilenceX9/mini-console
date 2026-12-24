// 功能页侧边的运行状态：主功能占正中，这里只说「正常吗、占多少、出过什么事」。完整记录在 /s/<id>。
(function(){
var M=window.mc,box=document.querySelector('.srail[data-id]');if(!M||!box)return;
var h=M.h,id=box.dataset.id,d=null,was='';
function pct(v){return v<0?'—':(v<10&&v>0?v.toFixed(1):Math.round(v))+'%'}
function row(k,v){return v?'<div><dt>'+k+'</dt><dd>'+v+'</dd></div>':''}
function draw(){var s=M.svc(id);if(!s)return;var l=M.look(s),u=d&&d.now,ev=d&&d.events.filter(function(e){return e.type==='down'||e.type==='up'||e.type==='restart'})[0];
var why=s.status==='bad'?s.detail:s.sleep||'';
var t='<div class="sr-hd"><h2>'+T('运行状态')+'</h2><span class="pill '+l[0]+'">'+h(l[1])+'</span></div>'+(why?'<p class="sr-why '+(s.status==='bad'?'bad':'')+'">'+h(why)+'</p>':'')+
'<div class="bars">'+s.bars.map(function(b){return '<u class="'+b.c+'" data-t="'+h(b.t)+'" title="'+h(b.t)+'"></u>'}).join('')+'</div><dl>'+
row(T('24 小时可用率'),h(s.up))+row(T('延迟'),h(s.lat))+(u?row('CPU',pct(u.cpu))+row(T('内存'),u.mb>=0?M.mb(Math.round(u.mb)):''):row(T('内存'),h(s.mem)))+
row(T('已运行'),d&&d.started?M.dur(M.state().now-d.started):'')+row(T('最近一次'),ev?h(ev.type==='down'?T('异常'):ev.type==='up'?T('恢复'):T('重启'))+' · '+M.when(ev.t):'')+'</dl>'+
'<div class="sr-act">'+(box.dataset.link?'<a class="btn" href="'+h(box.dataset.link)+'" target="_blank" rel="noopener">'+M.ic('ext')+T('原网页')+'</a>':'')+(s.label?'<button type="button" data-log="'+h(s.label)+'" data-name="'+h(s.name)+'">'+M.ic('log')+T('日志')+'</button>':'')+
(s.restart?'<button type="button" class="d" data-restart="'+h(s.label)+'" data-name="'+h(s.name)+'"'+(M.restartBusy(s.label)?' disabled':'')+'>'+M.ic('restart')+(M.restartBusy(s.label)?T('重启中…'):T('重启'))+'</button>':'')+'<a class="btn" href="/s/'+encodeURIComponent(id)+'">'+M.ic('gauge')+T('全部记录')+'</a></div>';
if(t!==was){was=t;box.innerHTML=t}}
function load(){M.getJSON('/api/detail?id='+encodeURIComponent(id)).then(function(j){d=j;draw()}).catch(function(){})}
window.mcSide={draw:draw};draw();load();setInterval(function(){if(!document.hidden)load()},30000);
})();
