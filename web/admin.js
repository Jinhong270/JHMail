import {t} from "./i18n.js"
import {$,$$,app,state,esc,icon,brand,spin,button,option,field,footer,avatar,date,size,notice,api,busy,on,dialog,hideModal,drawer,logout} from "./app.js"

const tabs={overview:"dashboard",accounts:"users",domains:"world",queue:"outbox",policy:"shield",audit:"logs"}
const primary=(id,title)=>button(id,"plus",title,"primary")
let data,page="overview"
const head=(title,extra="")=>`<div class="section-head"><h2>${t(title)}</h2>${extra}</div>`
const none=label=>`<div class="no-data">${icon("check")}${t(label)}</div>`
const userFor=id=>data.users.find(u=>u.id===id)
const aliases=u=>Object.values(u.aliases||{}).map(a=>a.name).join(", ")
const isAdmin=u=>u?.roles?.["@type"]==="Admin"
const quota=u=>Math.round((u.quotas?.maxDiskQuota||0)/1048576)
function events(items,logs=false){
  return items?.length?`<ul class="event-list">${items.map(e=>`<li>
    ${icon(logs?"logs":/failed|limited|rejected/.test(e.event)?"warning":"shield")}
    <div><strong>${esc(t(e.event))}</strong><span>${esc(e.user||e.level||"")} ${esc(e.ip||"")}</span></div>
    <time>${date(e.time||e.timestamp,true)}</time></li>`).join("")}</ul>`:none("noEntries")
}
function overview(){
  const stats=[["accounts",data.users.length,"users"],["domains",data.domains.length,"world"],["queue",data.queued??data.queue.length,"outbox"],["sessions",data.sessions,"system"]]
  const disk=data.disk, used=Math.max(0,disk.bytes-disk.free)
  return `<div class="stats">${stats.map(([key,value,ic])=>`<div><span class="stat-icon">${icon(ic)}</span><div><span>${t(key)}</span><b>${value}</b></div></div>`).join("")}</div>
    <div class="overview-grid"><section class="card">${head("recent",button("nav",null,"audit","link",'data-page="audit"'))}${events(data.audit.slice(0,8))}</section>
      <div class="stack">
        <section class="card storage">${head("storage")}<h2>${size(used)} <small>/ ${size(disk.bytes)}</small></h2><progress value="${used}" max="${disk.bytes}"></progress><p>${size(disk.free)} ${t("available")}</p></section>
        <section class="card">${head("policy",button("nav",null,"manage","link",'data-page="policy"'))}
        <div class="line"><span>${t("sources")}</span><b>${data.dnsbl}</b></div>
        <div class="line"><span>${t("quarantine")}</span><b>${data.spam.scoreSpam}</b></div>
        <div class="line"><span>${t("rejection")}</span><b>${data.spam.scoreReject||t("disabled")}</b></div></section>
        <section class="card health">${icon("shield")}<div><small>${t("hostname")}</small><b>${esc(data.system.defaultHostname)}</b></div></section>
      </div></div>`
}
function accounts(){
  return `<section class="card">${head("accounts",primary("addUser","addUser"))}<div class="data-list">${data.users.map(u=>{
    const self=state.user.id===u.id
    return `<article class="account-line" data-id="${esc(u.id)}">
      ${avatar(u.description||"",u.emailAddress)}
      <div class="cell"><b>${esc(u.description||u.name)}</b><span>${esc(u.emailAddress)}</span>${aliases(u)?`<small>${t("aliases")} · ${esc(aliases(u))}</small>`:""}</div>
      <span class="tag ${isAdmin(u)?"blue":""}">${t(isAdmin(u)?"adminRole":"userRole")}</span>
      <div class="cell"><span>${size(u.usedDiskQuota)} / ${quota(u)?size(u.quotas.maxDiskQuota):"∞"}</span></div>
      <div class="tools">${button("editUser","compose","edit")}${!isAdmin(u)?button("reset","key","reset"):""}${!self&&!u.primary?button("deleteUser","trash","deleteUser"):""}</div></article>`
  }).join("")}</div></section>`
}
function domainPage(){
  return `<section class="card">${head("domains",primary("addDomain","addDomain"))}<div class="data-list">${data.domains.map(d=>{
    const main=d.id===data.system.defaultDomainId
    return `<article data-id="${esc(d.id)}" class="domain-line">
      <div class="row">${icon("world")}<strong>${esc(d.name)}</strong>${main?`<span class="tag blue">${t("primary")}</span>`:""}<span class="grow"></span>
      <span class="tag ${d.enable?"green":""}">${t(d.enable?"enabled":"disabled")}</span>
      ${main||state.user.email.endsWith("@"+d.name)?"":button("toggleDomain",null,d.enable?"disable":"enable","link")}</div>
      <details><summary>DKIM</summary><p>${t("dnsHint")}</p><pre>${esc(d.dkim)}</pre>${button("copy","copy","copy","soft")}</details></article>`
  }).join("")}</div></section>`
}
function queuePage(){
  return `<section class="card">${head("queue")}${data.queue.length?data.queue.map(e=>`<article class="queue-line" data-id="${esc(e.id)}">
    <div class="row-between"><b>${esc(e.returnPath||"<>")}</b>${button("retry","refresh","retry","soft")}</div>
    <small>${date(e.createdAt,true)} · ${size(e.size)} · ${t("nextRetry")} ${date(e.nextRetry,true)}</small>
    ${Object.entries(e.recipients||{}).map(([k,v])=>`<div class="line"><span>${esc(k)}</span><b>${esc(v.status)} · ${Number(v.retry)}</b></div>`).join("")}
    </article>`).join(""):none("queueEmpty")}</section>`
}
function policy(){
  return `<section class="card policy">${head("policy")}<div class="line"><span>${t("sources")}</span><b>${data.dnsbl}</b></div>
    <form class="stack" id="policy"><p class="muted">${t("policyText")}</p>
    ${field("quarantine","spam","number",data.spam.scoreSpam,'required min=1 max=20 step="0.1"')}
    ${field("rejection","reject","number",data.spam.scoreReject,'required min=0 max=100 step="0.1"')}
    <div><button class="primary">${t("save")}</button></div></form></section>`
}

function render(){
  document.title=t(page)+" · JHMail"
  $(".admin-nav").innerHTML=Object.entries(tabs).map(([id,ic])=>button("nav",ic,id,"side-link "+(page===id?"active":""),`data-page="${id}"`)).join("")
  $(".admin-title").textContent=t(page)
  const pages={overview,accounts,domains:domainPage,queue:queuePage,policy,audit:()=>`<section class="card">${head("audit")}${events(data.audit)}</section><section class="card">${head("coreLog")}${events(data.logs,true)}</section>`}
  $(".admin-area").innerHTML=pages[page]()
  if(page==="policy")$("#policy").onsubmit=e=>{
    e.preventDefault()
    const {spam,reject}=Object.fromEntries(new FormData(e.target))
    busy(e.submitter,()=>mutate("policy",{spam:Number(spam),reject:Number(reject)}))
  }
}
async function refresh(){
  const result=await api("admin-get")
  if(!state.user)return
  data={...result,users:result.users||[],domains:result.domains||[],queue:result.queue||[],audit:result.audit||[],logs:result.logs||[]}
  render()
}
async function mutate(op,payload){
  await api("admin-"+op,payload)
  hideModal();notice(t("saved"));await refresh()
}
const passwordField=()=>field("newPassword","newPassword","password","","required minlength=12 maxlength=128 autocomplete=new-password")
function accountDialog(u){
  const create=!u
  const identity=create?`<div class="columns">${field("local","name","text","","required maxlength=64 autocapitalize=none")}<label class="field">${t("domain")}<select name="domain">${data.domains.filter(d=>d.enable).map(d=>option(d.id,d.name,data.system.defaultDomainId)).join("")}</select></label></div>${passwordField()}`:`<b>${esc(u.emailAddress)}</b>`
  dialog(t(create?"addUser":"editUser"),`<div class="dialog-body stack">
    ${identity}
    ${field("display","description","text",u?.description||"","maxlength=100")}
    ${field("quotaLabel","quota","number",create?256:quota(u)||256,"required min=1 max=1048576")}
    ${field("aliases","aliases","text",create?"":aliases(u),`placeholder="${t("aliasHint")}"`)}
    <label class="row"><input type="checkbox" name="admin" ${isAdmin(u)?"checked":""} ${u&&(u.id===state.user.id||u.primary)?"disabled":""}>${t("adminRole")}</label>
    </div>${footer()}`,input=>mutate(create?"create":"edit",{...input,id:u?.id,quota:Number(input.quota),admin:!!input.admin||!!u&&(u.id===state.user.id||u.primary),aliases:input.aliases.split(",").map(v=>v.trim()).filter(Boolean)}))
}
async function action(b){
  const id=b.closest("[data-id]")?.dataset.id
  switch(b.dataset.do){
    case "nav":page=b.dataset.page;app.classList.remove("drawer-open");render();$(".admin-area").scrollTop=0;return
    case "logout":return logout()
    case "settings":{const {settings}=await import("./settings.js");return settings("security")}
    case "menu":return drawer()
    case "refresh":return refresh()
    case "addUser":return accountDialog()
    case "editUser":return accountDialog(userFor(id))
    case "reset":return dialog(t("reset"),`<div class="dialog-body stack"><b>${esc(userFor(id).emailAddress)}</b><p>${t("resetHint")}</p>${passwordField()}</div>${footer("reset","danger")}`,d=>mutate("reset",{id,...d}))
    case "deleteUser":return dialog(t("deleteUser"),`<div class="dialog-body stack"><b>${esc(userFor(id).emailAddress)}</b><p>${t("typeEmail")}</p>${field("email","address","email","","required autocomplete=off")}</div>${footer("delete","danger")}`,d=>mutate("delete",{id,...d}))
    case "addDomain":return dialog(t("addDomain"),`<div class="dialog-body">${field("domain","domain","text","","required maxlength=253 placeholder=example.com")}</div>${footer("add")}`,d=>mutate("domain",d))
    case "toggleDomain":{const d=data.domains.find(x=>x.id===id);return dialog(t(d.enable?"disable":"enable"),`<div class="dialog-body">${esc(d.name)}</div>${footer("confirm")}`,()=>mutate("domain-toggle",{id,enabled:!d.enable}))}
    case "copy":await navigator.clipboard.writeText(data.domains.find(d=>d.id===id).dkim);notice(t("copied"));return
    case "retry":return mutate("retry",{id})
  }
}

export async function dashboard(){
  app.className="workspace admin"
  app.innerHTML=`<div class="scrim" data-do="menu"></div><aside class="sidebar">
    <div class="brand-line">${brand}${button("menu","close","close","tool mobile")}</div><div class="side-title">${t("control")}</div>
    <nav class="admin-nav"></nav><footer class="side-bottom"><a href="/" class="side-link">${icon("mail")}${t("webmail")}</a>${button("settings","settings","settings","side-link")}${button("logout","logout","signOut","side-link")}</footer></aside>
    <section class="desk"><header class="topbar">${button("menu","menu","menu","tool mobile")}<h1 class="admin-title">${t("admin")}</h1><span class="grow"></span>
    ${button("refresh","refresh","refresh")}<span class="identity">${avatar("",state.user.email)}<span>${esc(state.user.email)}</span></span></header>
    <div class="admin-area"><div class="center">${spin}</div></div></section>`
  const off=on(app,"click","[data-do]",b=>busy(b,()=>action(b)))
  state.cleanup=()=>{off();data=null}
  await refresh()
}
