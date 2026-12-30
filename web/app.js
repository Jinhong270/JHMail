import {lang, language, t, theme} from "./i18n.js"

export const $ = (q, parent=document) => parent.querySelector(q)
export const $$ = (q, parent=document) => [...parent.querySelectorAll(q)]
export const app = $("#app")
export const modal = $("#modal")
export const state = {user:null,boxes:[],identities:[],roles:{},quotas:[],cleanup:null}
export const adminPath = location.pathname === "/admin"
export const esc = (value="") => String(value ?? "").replace(/[&<>"']/g, c=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c]))
export const icon = (name,cl="") => `<svg aria-hidden="true" class="icon ${cl}"><use href="/icons.svg#${esc(name)}"></use></svg>`
export const brand = `<div class="brand"><img src="/mark.svg" width="34" height="34" alt="">JHMail</div>`
export const spin = `<span class="spinner" role="status" aria-label="${t("loading")}"></span>`
export const tag = (key,label=key) => `<span class="tag ${key}">${esc(t(label))}</span>`
export const button = (id,ic,key,cl="tool",more="") => `<button type="button" ${id?`data-do="${id}"`:""} class="${cl}" title="${esc(t(key))}" aria-label="${esc(t(key))}" ${more}>${ic?icon(ic):""}${cl.split(" ").includes("tool")?"":esc(t(key))}</button>`
export const option = (id,name,value) => `<option value="${esc(id)}" ${id===value?"selected":""}>${esc(name)}</option>`
export const field = (label,name,type="text",value="",more="") => `<label class="field"><span>${t(label)}</span><input type="${type}" name="${name}" value="${esc(value)}" ${more}></label>`
export const footer = (key="save",cl="primary") => `<footer class="actions">${button("close",null,"cancel","ghost")}<button class="${cl}" type="submit">${t(key)}</button></footer>`
export const avatar = (name="",email="")=>{
  const parts=(name||email||"?").split("@")[0].trim().split(/[\s.]+/)
  const initials=parts.slice(0,2).map(p=>Array.from(p)[0]||"").join("").toUpperCase()
  const color=Array.from(email||name).reduce((n,c)=>n+c.codePointAt(0),0)%7
  return `<span class="avatar color${color}" aria-hidden="true">${esc(initials||"?")}</span>`
}

export function size(n=0) {
  if (!Number.isFinite(n)||n<1) return "0 B"
  const i=Math.min(3, Math.floor(Math.log(n)/Math.log(1024)))
  return `${Number((n/1024**i).toFixed(1))} ${["B","KiB","MiB","GiB"][i]}`
}

export function date(value,full=false){
  const d=new Date(value), now=new Date()
  if (!value||Number.isNaN(d.getTime())) return "–"
  const args=full?{dateStyle:"medium",timeStyle:"short"}:d.toDateString()===now.toDateString()?{hour:"2-digit",minute:"2-digit"}:{month:"short",day:"numeric",year:d.getFullYear()===now.getFullYear()?undefined:"numeric"}
  return d.toLocaleString(lang,args)
}

export function notice(msg,bad=false){
  const node=document.createElement("div")
  node.className="toast"+(bad?" error":"")
  node.innerHTML=icon(bad?"warning":"check")+`<span>${esc(msg)}</span>`
  $("#toasts").append(node)
  setTimeout(()=>node.remove(),bad?6000:3000)
}

export class ApiError extends Error {
  constructor(code,status){super(t(code));this.code=code;this.status=status}
}
export async function api(op,input={},extra={}){
  const upload=input instanceof File
  let result,data
  try{
    result=await fetch("/api/"+op,{method:"POST",credentials:"same-origin",cache:"no-store",headers:{"X-JHMail":"1","X-CSRF":state.user?.csrf||"","Content-Type":upload?(input.type||"application/octet-stream"):"application/json"},body:upload?input:JSON.stringify(input),...extra})
    data=await result.json().catch(()=>({error:result.status===429?"rate":"core"}))
  }catch(err){
    if(err.name==="AbortError") throw err
    throw new ApiError("network",0)
  }
  if(!result.ok){
    if(result.status===401&&op!=="login"&&op!=="session"){
      signOutLocal()
      throw new ApiError("expired",401)
    }
    throw new ApiError(data.error==="signIn"?"wrong":data.error||"core",result.status)
  }
  return data
}

export function report(err){
  if(err.name==="AbortError")return
  const msg=err instanceof ApiError?err.message:t("network")
  const error=modal.open?$(".form-error",modal):$(".login-error")
  if(error){error.textContent=msg;error.hidden=false}
  else notice(msg,true)
}

export async function busy(btn,task){
  if(btn?.disabled)return
  if(btn){btn.disabled=true;btn.setAttribute("aria-busy","true")}
  try{return await task()}
  catch(err){report(err)}
  finally{if(btn){btn.disabled=false;btn.removeAttribute("aria-busy")}}
}

export function on(parent,ev,sel,fn){
  const run=e=>{const node=e.target.closest(sel);if(!node||!parent.contains(node))return
    Promise.resolve().then(()=>fn(node,e)).catch(report)
  }
  parent.addEventListener(ev,run)
  return ()=>parent.removeEventListener(ev,run)
}

export function hideModal(){
  modal.oncancel=null;modal.onclick=null;modal.onsubmit=null;modal.onchange=null
  modal.close();modal.replaceChildren()
}

export function dialog(title,body,submit=null,cl="",cancel=hideModal){
  if(modal.open)hideModal()
  modal.className=cl
  modal.setAttribute("aria-labelledby","dialog-title")
  modal.innerHTML=`<form method="dialog"><header class="dialog-heading"><h2 id="dialog-title">${esc(title)}</h2>${button("close","close","close")}</header><div class="form-error" role="alert" hidden></div>${body}</form>`
  modal.oncancel=e=>{e.preventDefault();cancel()}
  modal.onclick=e=>{if(e.target.closest('[data-do="close"]')||e.target===modal)cancel()}
  modal.onsubmit=e=>{
    e.preventDefault()
    $(".form-error",modal).hidden=true
    if(submit)busy(e.submitter,()=>submit(Object.fromEntries(new FormData(e.target)),e))
    else hideModal()
  }
  modal.showModal()
  $("input:not([type=hidden]), textarea",modal)?.focus()
}

export function ask(title,text,action,key="confirm",danger=false){
  dialog(title,`<div class="dialog-body"><p>${esc(text)}</p></div>${footer(key,danger?"danger":"primary")}`,async()=>{
    await action();hideModal()
  },"small")
}

export function preferences(){
  const langValue=localStorage.getItem("jh-language")||"auto"
  return `<label class="tiny-select">${icon("world")}<select aria-label="${t("language")}" data-pref="language">${option("auto",t("auto"),langValue)}${option("en","English",langValue)}${option("zh","简体中文",langValue)}</select>${icon("down")}</label>
  <label class="tiny-select">${icon(theme()==="light"?"sun":theme()==="dark"?"moon":"system")}<select aria-label="${t("theme")}" data-pref="theme">${["system","light","dark"].map(x=>option(x,t(x),theme())).join("")}</select>${icon("down")}</label>`
}
document.addEventListener("change",e=>{
  const el=e.target
  if(el.dataset.pref==="language"){language(el.value);location.reload()}
  if(el.dataset.pref==="theme"){
    theme(el.value)
    el.previousElementSibling.outerHTML=icon(theme()==="light"?"sun":theme()==="dark"?"moon":"system")
  }
})

export function drawer(){
  app.classList.toggle("drawer-open")
}
export function signOutLocal(){
  state.cleanup?.()
  state.cleanup=null;state.user=null;state.boxes=[];state.quotas=[];state.identities=[];state.roles={}
  hideModal()
  app.className=""
  loginPage()
}
export async function logout(){
  await api("logout")
  signOutLocal()
}

function loginPage(){
  document.title="JHMail"+(adminPath?" · "+t("admin"):"")
  app.removeAttribute("aria-busy")
  app.innerHTML=`<div class="login">
    <section class="art"><div>${brand}</div><h2>${t("hero")}</h2></section>
    <section class="entry">
      <div class="login-head">${brand}<div class="prefs">${preferences()}</div></div>
      <form id="sign" class="stack">
        <div class="login-icon">${icon(adminPath?"shield":"mail")}</div>
        <div><h1>${t(adminPath?"signAdmin":"signTitle")}</h1><p class="muted">${t(adminPath?"signAdminText":"signText")}</p></div>
        <div class="login-error" role="alert" hidden></div>
        ${field("email","email","email","","required autofocus autocomplete=username maxlength=254 spellcheck=false placeholder=name@example.com")}
        <label class="field"><span>${t("password")}</span><span class="with-tool"><input name="password" type="password" required autocomplete="current-password" maxlength="512">${button("reveal","eye","reveal")}</span></label>
        <label class="field" hidden id="otp"><span>${t("code")}</span><input inputmode="numeric" name="code" autocomplete="one-time-code" maxlength="6" pattern="[0-9]{6}" placeholder="000000"></label>
        <button class="primary wide" type="submit">${t("signIn")}${icon("right")}</button>
      </form>
      <footer class="login-footer"><div class="credit"><span>${icon("lock")}${t("encrypted")}</span><small>© 2026 Jinhong270</small></div><a class="link" href="${adminPath?"/":"/admin"}">${t(adminPath?"webmail":"admin")}${icon("right")}</a></footer>
    </section>
  </div>`
  const form=$("#sign")
  $('[data-do="reveal"]',form).onclick=e=>{
    const input=form.elements.password
    input.type=input.type==="text"?"password":"text"
    const title=t(input.type==="text"?"hide":"reveal")
    e.currentTarget.title=title;e.currentTarget.setAttribute("aria-label",title)
  }
  form.onsubmit=e=>{
    e.preventDefault()
    busy(e.submitter,async()=>{
      $(".login-error").hidden=true
      try{
        const user=await api("login",Object.fromEntries(new FormData(form)))
        form.reset()
        await enter(user)
      }catch(err){
        if(err.code==="otpRequired"){
          $("#otp").hidden=false;form.elements.code.required=true;form.elements.code.focus()
        }else if(!$("#otp")?.hidden&&form.elements.code){form.elements.code.value="";form.elements.code.focus()}
        throw err
      }
    })
  }
}

async function enter(user){
  state.user=user
  app.removeAttribute("aria-busy")
  if(adminPath){
    if(!user.admin){
      app.innerHTML=`<section class="center-card">${brand}<h1>${t("forbidden")}</h1><a class="primary" href="/">${t("webmail")}</a>${button("logout","logout","signOut","ghost")}</section>`
      $('[data-do="logout"]').onclick=()=>busy(null,logout)
      return
    }
    if(!user.mfa){
      const {settings}=await import("./settings.js")
      app.innerHTML=`<section class="center-card">${brand}<h1>${t("adminMfa")}</h1>${button("mfa","shield","mfa","primary")}<a class="link" href="/">${t("webmail")}</a>${button("logout","logout","signOut","ghost")}</section>`
      $('[data-do="mfa"]').onclick=()=>busy(null,()=>settings("security"))
      $('[data-do="logout"]').onclick=()=>busy(null,logout)
      return
    }
    const {dashboard}=await import("./admin.js");await dashboard()
  }else{
    const {mailbox}=await import("./mail.js");await mailbox()
  }
}

window.addEventListener("pageshow",e=>{if(e.persisted)location.reload()})
window.addEventListener("keydown",e=>{
  if(e.key==="Escape"&&!modal.open)app.classList.remove("drawer-open")
})
async function start(){
  try{await enter(await api("session"))}
  catch(err){
    if(err.status===401){loginPage();return}
    app.innerHTML=`<section class="center-card">${brand}<p>${t("core")}</p>${button("retry","refresh","refresh","primary")}</section>`
    $('[data-do="retry"]').onclick=()=>location.reload()
    report(err)
  }
}
start()
