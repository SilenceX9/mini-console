// 本地模型：对话在上，输入在下。对话只在这个页面里，刷新就没了。
(function(){
var M=window.mc,root=document.querySelector('#chat');if(!M||!root)return;
var h=M.h,f=root.querySelector('form'),inp=f.prompt,log=root.querySelector('.clog'),go=f.querySelector('.go'),file=f.querySelector('[type=file]'),pic=root.querySelector('.cpic1'),drop=root.querySelector('.cdrop'),clr=document.querySelector('#cclr'),ctl=null,img=null,past=[],tick=0;
var len=document.querySelector('#mt'),mdl=document.querySelector('#mdl');
[[len,'mlx.len'],[mdl,'mlx.model']].forEach(function(x){if(!x[0])return;var v=M.store(x[1]);if(v&&[].some.call(x[0].options,function(o){return o.value===v}))x[0].value=v;x[0].onchange=function(){M.store(x[1],x[0].value)}});
function grow(){inp.style.height='auto';inp.style.height=Math.min(inp.scrollHeight,200)+'px'}
function shrink(b){return new Promise(function(done,no){var u=URL.createObjectURL(b),im=new Image();im.onload=function(){var s=Math.min(1,1280/Math.max(im.width,im.height)),c=document.createElement('canvas');c.width=im.width*s;c.height=im.height*s;c.getContext('2d').drawImage(im,0,0,c.width,c.height);URL.revokeObjectURL(u);c.toBlob(function(x){x?done(x):no()},'image/jpeg',.85)};im.onerror=function(){URL.revokeObjectURL(u);no()};im.src=u})}
function take(b){if(!b)return;if(!/^image\//.test(b.type))return M.note(T('只能放图片'),'bad');shrink(b).then(function(x){if(img)URL.revokeObjectURL(img.url);img={b:x,url:URL.createObjectURL(x)};pic.hidden=false;pic.querySelector('img').src=img.url;inp.focus()}).catch(function(){M.note(T('这张图打不开'),'bad')})}
function unpic(keep){if(img&&!keep)URL.revokeObjectURL(img.url);img=null;pic.hidden=true;file.value=''}
file.onchange=function(){take(file.files[0])};pic.querySelector('button').onclick=function(){unpic()};f.querySelector('.addpic').onclick=function(){file.click()};
inp.addEventListener('paste',function(e){var i=[].filter.call(e.clipboardData.items,function(x){return /^image\//.test(x.type)})[0];if(i){e.preventDefault();take(i.getAsFile())}});
var depth=0;root.addEventListener('dragenter',function(e){e.preventDefault();if(!depth++)root.classList.add('drag')});root.addEventListener('dragleave',function(){if(!--depth)root.classList.remove('drag')});root.addEventListener('dragover',function(e){e.preventDefault()});root.addEventListener('drop',function(e){e.preventDefault();depth=0;root.classList.remove('drag');take(e.dataTransfer.files[0])});
function end(){log.scrollTop=log.scrollHeight}
function add(cls,html){var e=M.el('<div class="cm '+cls+'">'+html+'</div>');log.appendChild(e);root.classList.add('has');clr.hidden=false;end();return e}
function idle(){ctl=null;clearInterval(tick);root.classList.remove('busy');go.innerHTML=M.ic('send')+T('发送');go.type='submit'}
function run(text,pict){var me=ctl=new AbortController(),t0=Date.now();root.classList.add('busy');go.innerHTML=M.ic('stop')+T('停止');
add('me',(pict?'<img src="'+pict.url+'" alt="">':'')+'<p>'+h(text)+'</p>');var a=add('ai','<p class="cdots"><i></i><i></i><i></i></p><small></small>'),p=a.querySelector('p'),s=a.querySelector('small');
function sec(){return ((Date.now()-t0)/1000)}tick=setInterval(function(){var n=Math.floor(sec());if(n>=2)s.textContent=T('{0} 秒',n)+(n>=8&&!past.length?' · '+T('第一次要先加载模型'):'')},1000);
var d=new FormData();d.append('prompt',text);d.append('max_tokens',len.value);if(mdl)d.append('model',mdl.value);d.append('history',JSON.stringify(past.slice(-8)));if(pict)d.append('image',pict.b,'a.jpg');
M.getJSON('/mlx/run',{method:'POST',body:d,signal:me.signal}).then(function(j){if(ctl!==me)return;if(j.error)throw new Error(j.error);var t=sec();idle();past.push({role:'user',content:text},{role:'assistant',content:j.text});var mn=document.querySelector('.hero p');if(mn&&j.model)mn.textContent=j.model;p.className='';p.textContent=j.text||T('（没有内容）');s.innerHTML='<span>'+[j.tokens?T('每秒 {0} 个 token',(j.tokens/t).toFixed(t>j.tokens?1:0)):'',T('{0} 秒',t.toFixed(1)),j.model].filter(Boolean).map(h).join(' · ')+'</span><button type="button" class="link">'+T('复制')+'</button>';s.lastChild.onclick=function(){M.copy(j.text,this)};end()})
.catch(function(e){if(ctl!==me)return;idle();p.className='err';p.textContent=T('没答上来：{0}',e.message);s.innerHTML='<button type="button" class="link">'+T('再试一次')+'</button>';s.lastChild.onclick=function(){if(ctl)return;a.previousElementSibling.remove();a.remove();run(text,pict)}});
me.halt=function(){me.abort();idle();p.className='mut';p.textContent=T('已停止');s.textContent=''}}
f.onsubmit=function(e){e.preventDefault();if(ctl)return ctl.halt();var t=inp.value.trim();if(!t)return inp.focus();var x=img;unpic(true);inp.value='';grow();run(t,x)};
inp.addEventListener('input',grow);inp.addEventListener('keydown',function(e){if(e.key==='Enter'&&!e.shiftKey&&!e.isComposing&&e.keyCode!==229&&!matchMedia('(pointer:coarse)').matches){e.preventDefault();if(!ctl)f.requestSubmit()}});
root.querySelector('.ctry').onclick=function(e){var b=e.target.closest('button');if(b&&!ctl)run(b.textContent,null)};
clr.onclick=function(){if(ctl)ctl.halt();past=[];log.innerHTML='';root.classList.remove('has');clr.hidden=true;inp.focus()};
if(!matchMedia('(pointer:coarse)').matches)inp.focus();
})();
