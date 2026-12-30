import {t} from "./i18n.js"
import {$,$$,modal,state,esc,icon,button,option,field,footer,date,notice,api,busy,dialog,hideModal,preferences,signOutLocal,ask} from "./app.js"

const tabs={general:"settings",security:"shield",filters:"rules",senders:"users"}
const current=()=>field("current","password","password","","required autocomplete=current-password")
const code=()=>field("code","code","text","",'required autocomplete=one-time-code inputmode=numeric maxlength=6 pattern="[0-9]{6}"')
const secureInputs=()=>current()+(state.user.mfa?code():"")
const rules={From:"from",To:"to",Subject:"subject",Body:"ruleBody",AttachmentName:"fileName"}
const boxTitle=b=>b?t(b.role||b.name):""
const linkButton=(op,label,props="")=>button(op,null,label,"link",props)
function row(title,help,actions=""){
  return `<div class="setting-row"><div><b>${esc(title)}</b><small>${esc(help)}</small></div><div class="tools">${actions}</div></div>`
}
function rulesPage(data){
  const items=data.rules.map(r=>{
    const c=Object.values(r.conditions?.matchAll||{})[0]
    const act=r.actions, dest=Object.keys(act.moveTo||{})[0]
    const result=dest?t("move")+" "+boxTitle(state.boxes.find(b=>b.id===dest)):act.addKeywords?.$seen?t("markRead"):act.addKeywords?.$flagged?t("flagged"):t("filters")
    const brief=c?`${t(rules[c["@type"]]||"filters")} · ${Object.keys(c.values||{}).join(", ")} → ${result}`:""
    return row(r.name,brief,linkButton("rule-toggle",r.isEnabled?"disable":"enable",`data-id="${esc(r.id)}" data-enabled="${!r.isEnabled}"`)+button("rule-remove","trash","remove","tool",`data-id="${esc(r.id)}"`))
  })
  return `<div class="row-between"><h3>${t("filters")}</h3>${button("rule-add","plus","newRule","soft")}</div>${items.join("")||`<p class="muted">${t("noRules")}</p>`}`
}
function senderPage(data){
  return ["safe","blocked"].map(kind=>`<section><div class="row-between"><h3>${t(kind)}</h3>${button("sender-add","plus","add","soft",`data-kind="${kind}"`)}</div>${data[kind].map(v=>row(v.address,"",button("sender-remove","close","remove","tool",`data-kind="${kind}" data-id="${esc(v.id)}"`))).join("")||`<p class="muted">${t("noEntries")}</p>`}</section>`).join("")
}
function securityPage(data){
  const {admin,mfa}=state.user
  return `<section><h3>${esc(state.user.email)}</h3>
    ${row(t("password"),"",linkButton("password","changePassword"))}
    ${row(t("mfa"),t(mfa?"enabled":"disabled"),mfa?(admin?icon("shield"):linkButton("otp-disable","disable")):linkButton("otp-start","enable"))}
    ${admin&&!mfa?`<p class="warning">${t("adminMfa")}</p>`:""}</section>
    <section><div class="row-between"><h3>${t("appPasswords")}</h3>${admin&&!mfa?"":button("app-add","plus","add","soft")}</div><p class="muted">${t("appHint")}</p>
    ${data.apps.map(a=>row(a.description,date(a.createdAt,true),linkButton("app-remove","revoke",`data-id="${esc(a.id)}"`))).join("")}</section>`
}

async function securityForm(op){
  if(op==="app-add"){
    dialog(t("appPasswords"),`<div class="dialog-body stack"><p class="muted">${t("appHint")}</p>${field("device","name","text","","required maxlength=70")}${secureInputs()}</div>${footer("add")}`,async input=>{
      const data=await api(op,input)
      dialog(t("appPasswords"),`<div class="dialog-body stack"><p>${t("appOnce")}</p><code class="secret">${esc(data.secret)}</code>${button("copy","copy","copy","soft")}</div>${footer("done")}`,()=>settings("security"))
      $('[data-do="copy"]',modal).onclick=()=>busy(null,async()=>{await navigator.clipboard.writeText(data.secret);notice(t("copied"))})
    })
    return
  }
  let fields="",key=op
  if(op==="otp-start"){
    const data=await api("otp-start")
    key="otp-enable"
    fields=`<div class="qr"><img src="${esc(data.image)}" width="184" height="184" alt="TOTP"><div><p>${t("scan")}</p><code class="secret">${esc(data.key)}</code></div></div>${current()}${code()}`
  }else if(op==="otp-disable"){fields=secureInputs()}
  else fields=`${secureInputs()}${field("newPassword","newPassword","password","","required minlength=12 maxlength=128 autocomplete=new-password")}${field("repeat","repeat","password","","required minlength=12 maxlength=128 autocomplete=new-password")}<small>${t("weak")}</small>`
  dialog(t(op==="password"?"changePassword":"mfa"),`<div class="dialog-body stack">${fields}</div>${footer(op==="otp-disable"?"disable":"save")}`,async input=>{
    if(op==="password"&&input.newPassword!==input.repeat){notice(t("mismatch"),true);return}
    delete input.repeat
    await api(key,input);signOutLocal();notice(t("reauth"))
  })
}

function ruleForm(){
  const choices=Object.entries(rules).map(([id,k])=>option(id,t(k),"Subject")).join("")
  const actions=["move","star","read"].map((id,i)=>option(id,t(["move","flagged","markRead"][i]))).join("")
  const boxes=state.boxes.map(b=>option(b.id,boxTitle(b),state.roles.archive)).join("")
  dialog(t("newRule"),`<div class="dialog-body stack">
    ${field("name","name","text","","required maxlength=80")}
    <label class="field">${t("field")}<select name="field">${choices}</select></label>
    ${field("contains","value","text","","required maxlength=256")}
    <label class="field">${t("action")}<select name="action">${actions}</select></label>
    <label class="field" id="rule-box">${t("folders")}<select name="target">${boxes}</select></label>
    </div>${footer("add")}`,async input=>{await api("rule-add",input);await settings("filters")})
  modal.onchange=()=>{$("#rule-box").hidden=$('[name="action"]',modal).value!=="move"}
}
async function perform(op,ds,page){
  if(op==="tab")return settings(ds.page)
  if(["otp-start","otp-disable","password","app-add"].includes(op))return securityForm(op)
  if(op==="sender-add"){
    dialog(t(ds.kind),`<div class="dialog-body">${field("email","address","email","","required maxlength=254")}</div>${footer("add")}`,async input=>{await api(op,{...input,action:ds.kind});await settings(page)})
    return
  }
  if(op==="rule-add")return ruleForm()
  if(op==="rule-toggle"){await api(op,{id:ds.id,enabled:ds.enabled==="true"});return settings(page)}
  if(op.endsWith("-remove")){
    ask(t("remove"),t("confirmRemove"),async()=>{await api(op,{id:ds.id,action:ds.kind});notice(t("done"))},"remove",true)
  }
}

export async function settings(page="general"){
  if(page==="filters"&&!state.boxes.length){state.boxes=(await api("folders")).boxes||[]}
  const data=page==="general"?{}:await api("preferences")
  const body=page==="general"?`<section><h3>${t("general")}</h3><div class="prefs">${preferences()}</div><p class="muted">${t("privacy")}</p></section>`:page==="security"?securityPage(data):page==="filters"?rulesPage(data):senderPage(data)
  const tabsHtml=Object.entries(tabs).map(([k,ic])=>button("tab",ic,k,"tab"+(k===page?" chosen":""),`data-page="${k}"`)).join("")
  dialog(t("settings"),`<div class="tabs">${tabsHtml}</div><div class="dialog-body preferences">${body}</div>`,null,"settings-modal")
  $$('[data-do]:not([data-do="close"])',modal).forEach(b=>b.onclick=()=>busy(b,()=>perform(b.dataset.do,b.dataset,page)))
}
