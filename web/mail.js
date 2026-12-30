import {t} from "./i18n.js"
import {$,$$,app,modal,state,esc,icon,brand,spin,button,option,field,footer,avatar,date,size,notice,api,report,busy,on,dialog,hideModal,ask,drawer,logout} from "./app.js"

const roles=["inbox","star","sent","outbox","drafts","archive","junk","trash"]
const folderTitle=b=>b?.role&&roles.includes(b.role)?t(b.role):b?.name||""
const address=a=>a?.name||a?.email||t("unknown")
const addresses=list=>(list||[]).map(v=>v.email).join(", ")
const nameList=list=>(list||[]).map(v=>v.name?`${v.name} <${v.email}>`:v.email).join(", ")
const byId=id=>state.boxes.find(b=>b.id===id)
const roleName=id=>byId(id)?.role
const flag=(item,key)=>!!item.keywords?.["$"+key]
const belongs=(item,role)=>!!item?.mailboxIds?.[state.roles[role]]
const subject=m=>m.subject||t("noSubject")
const mark=(ic,key,extra="")=>button(key,ic,key,"tool",extra)
let current,active,selected,rows,request,reader,updated,refreshing
const empty=(ic,title,hint="")=>`<div class="empty"><span class="empty-icon">${icon(ic)}</span><h3>${t(title)}</h3>${hint?`<p>${t(hint)}</p>`:""}</div>`

function nav(){
  const q=state.quotas.find(v=>v.resourceType==="octets")
  const link=(k,id,name,count=0)=>`<button type="button" data-do="navigate" data-box="${esc(id)}" class="side-link ${current.box===id&&!current.query?"active":""}" ${current.box===id&&!current.query?'aria-current="page"':""}>${icon(k)}<span>${esc(name)}</span>${count?`<b>${count}</b>`:""}</button>`
  const boxes=roles.map(k=>{
    const id=state.roles[k]||k,b=byId(id)
    if(!b&&!["star","outbox"].includes(k))return ""
    return link(k,id,t(k),k==="drafts"?b.totalEmails:b?.unreadEmails)
  }).join("")
  const custom=state.boxes.filter(b=>!roles.includes(b.role)).map(b=>link("folder",b.id,b.name,b.unreadEmails)).join("")
  $(".side-nav").innerHTML=`${boxes}<div class="side-title"><span>${t("folders")}</span>${mark("plus","newFolder")}</div>${custom}`
  $(".capacity").innerHTML=q?.hardLimit?`<div class="row-between"><span>${size(q.used)}</span><span>${size(q.hardLimit)}</span></div><progress aria-label="${t("storage")}" max="${q.hardLimit}" value="${q.used}"></progress>`:""
}
async function syncFolders(){
  const user=state.user
  const r=await api("folders")
  if(user!==state.user)return
  state.boxes=r.boxes||[];state.identities=r.identities||[];state.quotas=r.quotas||[]
  state.roles=Object.fromEntries(state.boxes.filter(b=>b.role).map(b=>[b.role,b.id]))
  nav()
}
function title(){
  return current.query?t("searchResults"):folderTitle(byId(current.box))||t(current.box)
}
function listHeader(){
  const out=current.box==="outbox"
  const actions=selected.size?`<b>${selected.size} ${t("selected")}</b><div class="tools">${mark("read","markRead")}${mark("mail","markUnread")}${mark("star","flagged")}${mark("move","move")}${mark("trash",roleName(current.box)==="trash"?"permanent":"moveTrash")}</div>`:
    `<div class="filters">${["all","unread","files"].map(k=>`<button data-do="filter" data-kind="${k}" aria-pressed="${current.filter===k}">${t(k)}</button>`).join("")}</div>`
  $(".list-heading").innerHTML=`<div class="row-between"><h1>${esc(title())}${current.total!=null?`<small>${current.total}</small>`:""}</h1>${mark("refresh","refresh")}</div>
    ${out?`<p class="muted">${t("delivery")}</p>`:`<div class="row list-actions"><input aria-label="${t("selectAll")}" type="checkbox" id="all-mail" ${rows.length&&selected.size===rows.length?"checked":""} ${rows.length?"":"disabled"}>${actions}</div>`}`
  const check=$("#all-mail");if(check)check.indeterminate=selected.size>0&&selected.size<rows.length
  document.title=title()+" · JHMail"
}
function renderList(){
  listHeader()
  const out=current.box==="outbox"
  const list=$(".messages"),page=$(".pages")
  if(!rows.length){
    const searched=current.query||current.filter!=="all"
    list.innerHTML=empty(searched?"search":out?"outbox":"inbox",searched?"noResults":"noMessages",searched?"searchHint":"emptyHint")
    page.innerHTML=""
    return
  }
  if(out){
    list.innerHTML=rows.map(r=>{
      const deliveries=Object.entries(r.deliveryStatus||{})
      return `<article class="delivery-card"><strong>${esc(subject(r))}</strong><time>${date(r.sendAt,true)}</time>
        ${deliveries.map(([addr,d])=>`<div class="delivery-row"><span>${esc(addr)}</span><b class="${d.delivered==="yes"?"good":d.delivered==="no"?"bad":""}">${esc(t(d.delivered==="unknown"?"unknownDelivery":d.delivered))}</b></div><small>${esc(d.smtpReply||"")}</small>`).join("")||esc(t(r.undoStatus))}</article>`
    }).join("")
    page.innerHTML=""
    return
  }
  list.innerHTML=rows.map(m=>{
    const recipient=belongs(m,"sent")||belongs(m,"drafts")
    const person=(recipient?m.to:m.from)?.[0]
    const who=person?address(person):recipient?t("to"):t("unknown")
    const flagged=flag(m,"flagged")
    return `<article data-id="${esc(m.id)}" class="message ${flag(m,"seen")?"":"unread"} ${selected.has(m.id)?"selected":""} ${active?.id===m.id?"current":""}">
      <label class="pick">${avatar(person?.name,person?.email)}<input type="checkbox" aria-label="${t("select")} ${esc(subject(m))}" ${selected.has(m.id)?"checked":""}></label>
      <button class="msg-open" data-do="open"><span class="msg-who">${esc(who)}</span><time>${date(m.receivedAt)}</time><span class="msg-subject">${esc(subject(m))}</span><span class="preview">${m.hasAttachment?icon("paperclip"):""}${esc(m.preview||"")}</span></button>
      ${button(flagged?"unflag":"flagged","star",flagged?"unflag":"flagged","tool star-btn "+(flagged?"filled":""))}</article>`
  }).join("")
  const {total,offset,pageSize}=current
  page.innerHTML=total>pageSize?`${button("previous","left","previous","tool",offset===0?"disabled":"")}<span>${offset+1}–${offset+rows.length} / ${total}</span>${button("next","right","next","tool",offset+rows.length>=total?"disabled":"")}`:""
}
function blank(){
  reader?.abort()
  active=null;app.classList.remove("reading","expanded")
  $(".reader").innerHTML=`<section class="rest"><div class="paper"><img src="/mark.svg" alt=""></div><h2>${t("choose")}</h2><p>${t("chooseHint")}</p></section>`
  $$(".message.current").forEach(e=>e.classList.remove("current"))
}
async function load(keep=false){
  request?.abort()
  const controller=request=new AbortController()
  selected.clear()
  if(!keep)blank()
  rows=[];current.total=null
  nav();listHeader()
  $(".messages").innerHTML=`<div class="center">${spin}</div>`
  $(".pages").innerHTML=""
  try{
    const out=current.box==="outbox"
    const data=await api(out?"outbox":"list",out?{}:{
      folder:current.query||current.box==="star"?"":current.box,offset:current.offset,
      query:current.query,flag:current.box==="star"&&!current.query,action:current.filter==="all"?"":current.filter
    },{signal:controller.signal})
    if(controller.signal.aborted||!state.user)return
    rows=data.items||[]
    current.total=data.total??rows.length
    current.pageSize=data.pageSize||40
    if(!rows.length&&current.offset>0){current.offset=Math.max(0,current.offset-current.pageSize);return load()}
    if(keep&&active&&!rows.some(m=>m.id===active.id))blank()
    renderList()
    $(".messages").scrollTop=0;updated=Date.now()
  }catch(err){
    if(!controller.signal.aborted&&$(".messages"))$(".messages").innerHTML=empty("warning","core")
    throw err
  }
}
async function refresh(){
  if(refreshing)return
  refreshing=true
  try{await syncFolders();await load(true)}finally{refreshing=false}
}
async function navigate(box,query=""){
  current={box,filter:"all",offset:0,query}
  $("#search").elements.query.value=query
  $(".clear-search").hidden=!query
  app.classList.remove("drawer-open")
  await load()
}
function attachments(m){
  return m.files?.length?`<div class="attachments">${m.files.map(f=>`<a href="/file/${encodeURIComponent(m.id)}/${Number(f.index)}" class="file" download title="${esc(f.name)}">
    ${icon(f.risk?"warning":"paperclip")}<span><b>${esc(f.name)}</b><small>${size(f.size)}${f.risk?" · "+t("blockedFile"):""}</small></span>${icon("download")}</a>`).join("")}</div>`:""
}

function drawReader(m){
  const person=m.from?.[0]
  const trashed=belongs(m,"trash"),spam=belongs(m,"junk")
  const fallback=m.html&&!m.text
  $(".reader").innerHTML=`<div class="reader-tools">
    ${button("back","back","back","tool mobile-back")}
    <div class="tools">${mark("archive","archive")}${mark("move","move")}${mark(spam?"inbox":"junk",spam?"notJunk":"spam")}${mark("trash",trashed?"permanent":"moveTrash")}${trashed?mark("inbox","restore"):""}</div>
    <div class="tools">${mark("mail","markUnread")}${button(flag(m,"flagged")?"unflag":"flagged","star",flag(m,"flagged")?"unflag":"flagged","tool star-btn "+(flag(m,"flagged")?"filled":""))}${button("expand",app.classList.contains("expanded")?"shrink":"expand",app.classList.contains("expanded")?"shrink":"expand","tool desktop")}</div>
  </div><div class="read-scroll">
    <article class="letter">
      <h2 dir="auto">${esc(subject(m))}</h2>
      <div class="sender">${avatar(person?.name,person?.email)}<div class="grow"><b>${esc(address(person))}</b>${person?.name&&person.name!==person.email?`<span>${esc(person.email)}</span>`:""}</div><time>${date(m.receivedAt,true)}</time></div>
      <details class="recipients"><summary>${esc(t("to"))} · ${esc(addresses(m.to)||t("me"))}</summary>${["from","to","cc","bcc"].filter(k=>m[k]?.length).map(k=>`<p><b>${t(k)}</b> ${esc(nameList(m[k]))}</p>`).join("")}<a class="link" href="/file/${encodeURIComponent(m.id)}/original" download>${t("original")}</a></details>
      ${m.risk?`<div class="warning">${icon("warning")}${t("risk")}</div>`:""}
      ${m.html?`<div class="format-row">${m.remote?`<span>${icon("shield")}${t("remote")}</span>`:""}${!fallback?button("format",null,"plain","link"):""}</div>`:""}
      <section class="body-content" dir="auto">${m.html||esc(m.text)}</section>
      ${m.truncated?`<p class="warning">${t("truncated")}</p>`:""}
      ${attachments(m)}
      <footer class="letter-actions">${button("reply","reply","reply","soft")}${(m.to?.length||0)+(m.cc?.length||0)>1?button("replyAll","reply","replyAll","soft"):""}${button("forward","forward","forward","ghost")}</footer>
    </article></div>`
  $(".body-content").classList.toggle("plain",!m.html)
}
async function openMail(id){
  reader?.abort()
  const controller=reader=new AbortController()
  if(!belongs(rows.find(r=>r.id===id),"drafts")){
    app.classList.add("reading")
    $(".reader").innerHTML=`<div class="center">${spin}</div>`
  }
  try{
    const m=await api("open",{id},{signal:controller.signal})
    if(controller.signal.aborted||!state.user)return
    if(belongs(m,"drafts")){
      if(!m.truncated){blank();compose("draft",m);return}
      app.classList.add("reading");notice(t("draftTooLong"),true)
    }
    active=m
    drawReader(m)
    $$(".message").forEach(row=>row.classList.toggle("current",row.dataset.id===id))
    if(!flag(m,"seen"))await change([id],"seen",true)
  }catch(err){if(!controller.signal.aborted)blank();throw err}
}
async function change(ids,action,value=true){
  if(!ids.length)return
  await api("change",{ids,action,...(action==="move"?{target:value}:{flag:value})})
  if(action==="delete"||action==="move"){
    if(ids.includes(active?.id))blank()
    await refresh()
    return
  }
  for(const m of [...rows,active]){
    if(!m||!ids.includes(m.id))continue
    m.keywords||={}
    m.keywords["$"+action]=value
  }
  if(action==="flagged"&&active)drawReader(active)
  if(action==="seen"&&!value&&ids.includes(active?.id))blank()
  if(action==="flagged"&&current.box==="star"&&!value){await refresh();return}
  const offset=$(".messages").scrollTop
  renderList();$(".messages").scrollTop=offset
  if(action==="seen")await syncFolders()
}
function moveChoice(ids){
  const folders=state.boxes.map(b=>`<button type="button" class="side-link" data-target="${esc(b.id)}">${icon(roles.includes(b.role)?b.role:"folder")}${esc(folderTitle(b))}</button>`).join("")
  dialog(t("move"),`<div class="dialog-body">${folders}</div>`,null,"small")
  $$("[data-target]",modal).forEach(b=>b.onclick=()=>busy(b,async()=>{await change(ids,"move",b.dataset.target);hideModal()}))
}
function createFolder(){
  dialog(t("newFolder"),`<div class="dialog-body">${field("name","name","text","","required maxlength=100")}</div>${footer("add")}`,async d=>{
    const b=await api("folder",d);hideModal();await syncFolders();await navigate(b.id)
  },"small")
}

function compose(kind="new",m={}){
  const reply=kind==="reply"||kind==="replyAll",draft=kind==="draft",forward=kind==="forward"
  const ids=state.identities
  const mine=ids.map(i=>i.email.toLowerCase())
  const replyTo=m.replyTo?.length?m.replyTo:m.from
  const all=[...(replyTo||[]),...(m.to||[]),...(m.cc||[])].map(a=>a.email).filter(a=>a&&!mine.includes(a.toLowerCase()))
  const recipient=draft?addresses(m.to):kind==="replyAll"?[...new Set(all)].join(", "):reply?addresses(replyTo):""
  const sender=ids.find(i=>i.email===(draft?m.from?.[0]:m.to?.[0])?.email)?.id||ids[0]?.id
  const prefix=reply?"Re: ":forward?"Fwd: ":""
  const initialSubject=prefix&&!(reply&&/^re:/i.test(m.subject||""))?prefix+subject(m):m.subject||""
  const quoted=reply?`\n\n${date(m.sentAt||m.receivedAt,true)} · ${nameList(m.from)}\n> ${(m.text||"").replaceAll("\n","\n> ")}`:
    forward?`\n\n— ${t("forwarded")} —\n${t("from")}: ${nameList(m.from)}\n${t("to")}: ${nameList(m.to)}\n${t("subject")}: ${subject(m)}\n\n${m.text||""}`:""
  const files=draft||forward?[...(m.files||[])]:[]
  let dirty=reply||forward,working=false,draftID=draft?m.id:""
  const addr=(name,value="")=>`<label class="address"><span>${t(name)}</span><input autocomplete="off" maxlength="4096" name="${name}" value="${esc(value)}" placeholder="${name==="to"?t("addresses"):""}"></label>`
  dialog(t(draft?"drafts":reply?kind:forward?"forward":"newMessage"),`<div class="composer">
    <label class="address"><span>${t("from")}</span><select name="from" required>${ids.map(i=>option(i.id,i.email,sender)).join("")}</select></label>
    <div class="to-line">${addr("to",recipient)}${button("more",null,"cc","link")}${button("more",null,"bcc","link")}</div>
    <div id="copy-fields" ${draft&&(m.cc?.length||m.bcc?.length)?"":"hidden"}>${addr("cc",draft?addresses(m.cc):"")}${addr("bcc",draft?addresses(m.bcc):"")}</div>
    <input name="subject" class="compose-subject" aria-label="${t("subject")}" placeholder="${t("subject")}" value="${esc(initialSubject)}" maxlength="850">
    <textarea name="text" dir="auto" placeholder="${t("body")}" aria-label="${t("body")}" maxlength="900000">${esc(draft?m.text:quoted)}</textarea>
    <div class="compose-files"></div>
    <div id="discard" class="warning" hidden><span>${t("unsaved")}</span>${button("discard",null,"discard","link")}</div>
  </div>
  <footer class="compose-foot"><input type="file" hidden multiple id="upload">${mark("paperclip","addFile")}<small>${t("fileHint")}</small><span class="grow"></span>${button("draft","save","saveDraft","ghost")}<button type="submit" class="primary" data-do="submit">${t("send")}${icon("sent")}</button></footer>`,()=>save(true),"compose-modal",()=>{
    if(working)return
    if(!dirty){hideModal();return}
    $("#discard").hidden=false
  })
  const form=$("form",modal),input=$("#upload")
  const redraw=()=>{
    $(".compose-files").innerHTML=files.map((f,i)=>`<span class="chip">${icon(f.risk?"warning":"paperclip")}<b>${esc(f.name)}</b><small>${size(f.size)}</small>${button("remove","close","remove","tool",`data-index="${i}"`)}</span>`).join("")
  }
  const lock=async fn=>{
    if(working)return
    working=true
    $$("button,input,textarea,select",form).forEach(b=>b.disabled=true)
    try{await fn()}finally{
      working=false
      $$("button,input,textarea,select",form).forEach(b=>b.disabled=false)
    }
  }
  const save=async send=>{
    if(working)return
    const data=Object.fromEntries(new FormData(form))
    await lock(async()=>{
      try{
        const r=await api(send?"submit":"draft",{...data,files,draftID,replyID:reply?m.id:""})
        draftID=r.id
        if(send&&!r.submitted){
          $(".form-error",modal).textContent=t("submitFail")+" "+t(r.reason)
          $(".form-error",modal).hidden=false
          dirty=false;return
        }
        dirty=false;hideModal();notice(t(send?"sentOK":"saved"));await refresh()
      }catch(err){
        if(send&&err.code==="network")notice(t("interrupted"),true)
        throw err
      }
    })
  }
  form.oninput=()=>{dirty=true;$("#discard").hidden=true}
  form.onclick=e=>{
    const b=e.target.closest("button")
    if(!b||working)return
    switch(b.dataset.do){
      case "discard":hideModal();break
      case "more":$("#copy-fields").hidden=!$("#copy-fields").hidden;break
      case "addFile":input.click();break
      case "remove":files.splice(Number(b.dataset.index),1);dirty=true;redraw();break
      case "draft":save(false).catch(report);break
    }
  }
  input.onchange=()=>lock(async()=>{
    const batch=[...input.files];input.value=""
    if(files.length+batch.length>20||[...files,...batch].reduce((n,f)=>n+f.size,0)>12*1024**2){notice(t("tooBig"),true);return}
    for(const file of batch){
      const result=await api("upload",file)
      files.push({...result,name:file.name});dirty=true;redraw()
    }
  }).catch(report)
  redraw()
  const focus=recipient?form.elements.text:form.elements.to
  focus.focus();focus.setSelectionRange(0,0)
}

async function action(b){
  const op=b.dataset.do
  const message=b.closest("[data-id]")?.dataset.id
  const ids=message?[message]:b.closest(".reader")&&active?[active.id]:[...selected]
  switch(op){
    case "navigate":return navigate(b.dataset.box)
    case "refresh":return refresh()
    case "back":return blank()
    case "clear":return navigate(state.roles.inbox)
    case "menu":return drawer()
    case "compose":app.classList.remove("drawer-open");return compose()
    case "reply":case "replyAll":case "forward":return compose(op,active)
    case "expand":app.classList.toggle("expanded");drawReader(active);break
    case "format":{
      const body=$(".body-content")
      if(body.classList.toggle("plain")){body.textContent=active.text;b.textContent=t("rich")}
      else{body.innerHTML=active.html;b.textContent=t("plain")}
      b.setAttribute("aria-label",b.textContent);b.title=b.textContent;break
    }
    case "filter":current.filter=b.dataset.kind;current.offset=0;return load()
    case "previous":case "next":current.offset+=current.pageSize*(op==="next"?1:-1);return load()
    case "open":return openMail(message)
    case "newFolder":return createFolder()
    case "flagged":case "unflag":return change(ids,"flagged",op==="flagged")
    case "markRead":case "markUnread":return change(ids,"seen",op==="markRead")
    case "archive":case "spam":case "moveTrash":case "restore":case "notJunk":
      return change(ids,"move",state.roles[{archive:"archive",spam:"junk",moveTrash:"trash",restore:"inbox",notJunk:"inbox"}[op]])
    case "permanent":return ask(t("permanent"),t("confirmDelete"),()=>change(ids,"delete"),"permanent",true)
    case "move":return moveChoice(ids)
    case "settings":{const {settings}=await import("./settings.js");return settings()}
    case "logout":return logout()
  }
}

export async function mailbox(){
  const user=state.user
  active=null;current={box:"inbox",query:"",filter:"all",offset:0};selected=new Set();rows=[]
  app.className="workspace"
  app.innerHTML=`<div class="scrim" data-do="menu"></div><aside class="sidebar">
    <div class="brand-line">${brand}${button("menu","close","close","tool mobile")}</div>
    ${button("compose","compose","compose","primary compose-button")}
    <nav class="side-nav" aria-label="${t("mailbox")}"></nav>
    <div class="capacity"></div>
    <footer class="side-bottom">${user.admin?`<a class="side-link" href="/admin">${icon("dashboard")}${t("admin")}</a>`:""}
    ${button("settings","settings","settings","side-link")}${button("logout","logout","signOut","side-link")}</footer>
  </aside>
  <section class="desk">
    <header class="topbar">${button("menu","menu","menu","tool mobile")}
      <form id="search" role="search">${icon("search")}<input aria-label="${t("search")}" name="query" type="text" maxlength="350" placeholder="${t("search")}" autocomplete="off">${button("clear","close","close","tool clear-search","hidden")}<kbd>/</kbd></form>
      <div class="tools identity">${button("settings","settings","settings","tool desktop")}<button data-do="settings" aria-label="${esc(user.email)}" title="${esc(user.email)}">${avatar("",user.email)}<span>${esc(user.email)}</span>${icon("down")}</button></div>
    </header>
    <div class="panes"><section class="list-pane"><header class="list-heading"></header><div class="messages"></div><footer class="pages"></footer></section><section class="reader"></section></div>
    ${button("compose","compose","compose","tool fab")}
  </section>`
  blank()
  const detach=on(app,"click","[data-do]",b=>busy(b.tagName==="BUTTON"?b:null,()=>action(b)))
  const check=on(app,"change",'input[type="checkbox"]',b=>{
    if(b.id==="all-mail"){
      selected=new Set(b.checked?rows.map(r=>r.id):[])
      $$(".message").forEach(el=>{$("input",el).checked=b.checked;el.classList.toggle("selected",b.checked)})
    }else{
      const row=b.closest(".message")
      if(!row)return
      if(b.checked)selected.add(row.dataset.id);else selected.delete(row.dataset.id)
      row.classList.toggle("selected",b.checked)
    }
    listHeader()
  })
  $("#search").onsubmit=e=>{
    e.preventDefault()
    const q=e.target.elements.query.value.trim()
    navigate(state.roles.inbox,q).catch(report)
    e.target.elements.query.blur()
  }
  const key=e=>{
    if(modal.open||/INPUT|TEXTAREA|SELECT/.test(e.target.tagName)||e.altKey||e.ctrlKey||e.metaKey)return
    if(e.key==="/"){e.preventDefault();$("#search input").focus()}
    if(e.key==="Escape"&&active)blank()
    if(e.key==="c"&&state.identities.length)compose()
  }
  const focus=()=>{if(!document.hidden&&!modal.open&&!active&&!selected.size&&Date.now()-updated>60000)refresh().catch(report)}
  document.addEventListener("keydown",key)
  document.addEventListener("visibilitychange",focus)
  state.cleanup=()=>{detach();check();request?.abort();reader?.abort();document.removeEventListener("keydown",key);document.removeEventListener("visibilitychange",focus);active=null;rows=[]}
  await syncFolders()
  if(user===state.user)await navigate(state.roles.inbox)
}
