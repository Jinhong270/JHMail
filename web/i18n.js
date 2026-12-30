const strings = {
  reloadFailed: ["Settings were saved, but the mail server could not reload them. Retry or restart the mail service.", "配置已保存，邮件服务重载失败。请重试或重启邮件服务。"],
  original: ["Download original (.eml)", "下载原始邮件 (.eml)"],
  draftTooLong: ["This draft is too long to edit here. Open it in your IMAP client to keep all the text.", "此草稿过长，请用 IMAP 客户端编辑以保留完整内容。"],
  signTitle: ["Welcome back", "欢迎回来"],
  signAdmin: ["Administrator sign-in", "管理员登录"],
  signText: ["Sign in to your mailbox.", "登录你的邮箱。"],
  signAdminText: ["Manage your mail server securely.", "安全地管理你的邮件服务器。"],
  email: ["Email address", "邮箱地址"], password: ["Password", "密码"], code: ["Authenticator code", "动态验证码"],
  signIn: ["Sign in", "登录"], admin: ["Administration", "管理后台"], webmail: ["Webmail", "网页邮箱"],
  signOut: ["Sign out", "退出登录"], language: ["Language", "语言"], theme: ["Theme", "主题"],
  light: ["Light", "浅色"], dark: ["Dark", "深色"], system: ["System", "跟随系统"], auto: ["Automatic", "自动"],
  hero: ["Your mail, your server.", "自己的邮箱，自己的服务器。"], encrypted: ["Encrypted connection", "连接已加密"],
  reveal: ["Show password", "显示密码"], hide: ["Hide password", "隐藏密码"], settings: ["Settings", "设置"],
  general: ["Appearance", "外观"], security: ["Security", "安全"], privacy: ["Remote images are blocked. Scripts and embedded forms are removed.", "已阻止远程图片，并移除脚本和嵌入式表单。"],
  search: ["Search all mail", "搜索所有邮件"], close: ["Close", "关闭"], cancel: ["Cancel", "取消"], done: ["Done", "完成"],
  back: ["Back", "返回"], save: ["Save", "保存"], edit: ["Edit", "编辑"], add: ["Add", "添加"], manage: ["Manage", "管理"],
  copy: ["Copy", "复制"], copied: ["Copied", "已复制"], menu: ["Menu", "菜单"], refresh: ["Refresh", "刷新"],
  mailbox: ["Mailbox", "邮箱"], folders: ["Folders", "文件夹"], newFolder: ["New folder", "新建文件夹"],
  compose: ["Compose", "写邮件"], inbox: ["Inbox", "收件箱"], star: ["Starred", "星标邮件"], outbox: ["Outbox", "发件箱"],
  drafts: ["Drafts", "草稿箱"], sent: ["Sent", "已发送"], archive: ["Archive", "归档"], junk: ["Spam", "垃圾邮件"], trash: ["Trash", "回收站"],
  unread: ["Unread", "未读"], all: ["All", "全部"], files: ["Attachments", "附件"], filter: ["Filter", "筛选"],
  next: ["Next page", "下一页"], previous: ["Previous page", "上一页"], flagged: ["Add star", "添加星标"], unflag: ["Remove star", "移除星标"],
  markRead: ["Mark as read", "标记为已读"], markUnread: ["Mark as unread", "标记为未读"], move: ["Move to", "移动到"],
  restore: ["Move to inbox", "移至收件箱"], notJunk: ["Not spam", "不是垃圾邮件"], spam: ["Move to spam", "移至垃圾邮件"],
  moveTrash: ["Move to trash", "移至回收站"], delete: ["Delete", "删除"], permanent: ["Delete forever", "永久删除"],
  confirmDelete: ["Permanently delete the selected messages? This cannot be undone.", "永久删除选中的邮件？此操作无法撤销。"],
  selectAll: ["Select all on page", "选中本页全部邮件"], select: ["Select", "选择"], selected: ["selected", "已选择"],
  noSubject: ["(No subject)", "（无主题）"], unknown: ["Unknown sender", "未知发件人"], me: ["Me", "我"],
  noMessages: ["No messages here", "这里还没有邮件"], noResults: ["No matches", "没有匹配的邮件"],
  emptyHint: ["New messages will appear here.", "新邮件会显示在这里。"], searchHint: ["Try a different search or filter.", "请更换搜索词或筛选条件。"],
  choose: ["Select a message", "选择一封邮件"], chooseHint: ["Open a message from the list to read it here.", "从列表打开邮件，即可在此阅读。"],
  searchResults: ["Search results", "搜索结果"], view: ["Open", "打开"], expand: ["Expand", "展开"], shrink: ["Exit full view", "退出全屏阅读"],
  reply: ["Reply", "回复"], replyAll: ["Reply all", "回复全部"], forward: ["Forward", "转发"], forwarded: ["Forwarded message", "转发的邮件"],
  to: ["To", "收件人"], cc: ["Cc", "抄送"], bcc: ["Bcc", "密送"], from: ["From", "发件人"], subject: ["Subject", "主题"],
  newMessage: ["New message", "写邮件"], body: ["Write your message…", "输入邮件正文…"], send: ["Send", "发送"],
  addresses: ["Separate addresses with commas", "多个地址用英文逗号分隔"], addFile: ["Attach files", "添加附件"],
  fileHint: ["12 MiB total", "合计不超过 12 MiB"], discard: ["Discard changes", "放弃更改"], saveDraft: ["Save draft", "保存草稿"],
  unsaved: ["Save your changes to Drafts?", "将更改保存到草稿箱？"], saved: ["Saved", "已保存"], sentOK: ["Message submitted", "邮件已提交"],
  submitFail: ["Submission failed. Your draft is saved. Check Outbox before retrying.", "提交失败，草稿已保存。重试前请先检查发件箱。"],
  interrupted: ["Check Sent and Outbox before trying again.", "重试前请先检查已发送和发件箱。"],
  remote: ["Images blocked", "已阻止图片"], risk: ["Use caution. Verify the sender before opening links or files.", "请留意风险，打开链接或文件前先核实发件人。"],
  riskyFile: ["This file type is blocked. Remove it to continue.", "此类附件已被阻止，请先移除。"], blockedFile: ["Potentially unsafe file", "可能不安全的文件"],
  plain: ["Plain text", "纯文本"], rich: ["Formatted", "格式化正文"], truncated: ["Long message shortened. Read the full message in an IMAP client.", "长邮件已截短，可在 IMAP 客户端查看完整内容。"],
  download: ["Download", "下载"], details: ["Details", "详情"], delivery: ["Delivery status", "投递状态"],
  queued: ["Queued", "排队中"], yes: ["Delivered", "已送达"], no: ["Failed", "失败"], unknownDelivery: ["Unknown", "未知"],
  final: ["Processed", "已处理"], pending: ["Pending", "等待中"], canceled: ["Canceled", "已取消"],
  changePassword: ["Change password", "更改密码"], current: ["Current password", "当前密码"], newPassword: ["New password", "新密码"],
  repeat: ["Confirm new password", "确认新密码"], mismatch: ["Passwords do not match.", "两次输入的密码不一致。"],
  weak: ["Use 12–128 characters. Choose an uncommon password. Avoid starting with $ or {.", "请使用 12–128 个字符的独特密码，不要以 $ 或 { 开头。"],
  mfa: ["Two-step verification", "两步验证"], enable: ["Enable", "启用"], disable: ["Disable", "停用"], enabled: ["Enabled", "已启用"], disabled: ["Disabled", "已停用"],
  adminMfa: ["Set up two-step verification to access administration.", "请先设置两步验证，才能使用管理后台。"],
  scan: ["Scan this QR code in an authenticator, or enter the key manually. Enter the current password and six-digit code to finish.", "用身份验证器扫描二维码或手动输入密钥，然后输入当前密码和六位验证码完成设置。"],
  otpRequired: ["Enter the six-digit code from your authenticator.", "请输入身份验证器中的六位动态验证码。"],
  badOtp: ["The code is invalid or expired.", "验证码错误或已过期。"], newCode: ["Wait for a new code and try again.", "请等待下一组验证码后重试。"],
  confirmFailed: ["Check your password and code.", "请检查密码和验证码。"], reauth: ["Security updated. Sign in again.", "安全设置已更新，请重新登录。"],
  appPasswords: ["App passwords", "应用专用密码"], appHint: ["Use a separate password for each IMAP and SMTP client. A new code is needed if you just signed in with two-step verification.", "为每个 IMAP 和 SMTP 客户端单独创建密码。刚用两步验证登录时请等待下一组验证码。"],
  appOnce: ["Copy this password now. It will only be shown once.", "请现在复制密码，之后将无法再次查看。"], device: ["Device name", "设备名称"], revoke: ["Revoke", "撤销"],
  filters: ["Mail rules", "过滤规则"], senders: ["Sender lists", "发件人名单"], safe: ["Allowed senders", "白名单"], blocked: ["Blocked senders", "黑名单"],
  newRule: ["New rule", "新建规则"], field: ["When", "当"], contains: ["Contains", "包含"], action: ["Then", "执行"], fileName: ["Attachment name", "附件名称"],
  ruleBody: ["Body", "正文"], noRules: ["No rules yet", "暂无过滤规则"], noEntries: ["No entries", "暂无记录"], name: ["Name", "名称"], remove: ["Remove", "移除"],
  overview: ["Overview", "概览"], accounts: ["Accounts", "账户"], domains: ["Domains", "域名"], queue: ["Delivery queue", "投递队列"], policy: ["Spam protection", "反垃圾策略"], audit: ["Security log", "安全日志"],
  control: ["Control panel", "控制面板"], online: ["Connected", "已连接"], storage: ["Storage", "存储"], available: ["available", "可用"], used: ["used", "已用"],
  sessions: ["Web sessions", "网页会话"], recent: ["Recent activity", "最近活动"], coreLog: ["Mail service events", "邮件服务事件"], hostname: ["Server hostname", "服务器主机名"],
  addUser: ["Add account", "添加账户"], editUser: ["Edit account", "编辑账户"], local: ["Username", "用户名"], display: ["Display name", "显示名称"], domain: ["Domain", "域名"], aliases: ["Aliases", "别名"],
  aliasHint: ["Local parts, separated by commas", "只填 @ 前的部分，英文逗号分隔"], quotaLabel: ["Quota (MiB)", "配额（MiB）"], adminRole: ["Administrator", "管理员"], userRole: ["User", "用户"],
  reset: ["Reset password", "重置密码"], resetHint: ["Resets the password and removes two-step verification and existing app passwords.", "重置登录密码并移除两步验证和现有应用专用密码。"],
  deleteUser: ["Delete account", "删除账户"], typeEmail: ["All messages will be deleted. Type the complete address to confirm.", "将删除所有邮件，输入完整邮箱地址确认。"],
  addDomain: ["Add domain", "添加域名"], primary: ["Primary", "主域名"], dnsHint: ["Publish this DKIM record together with the MX, SPF and DMARC records at your DNS provider.", "请在 DNS 服务商处发布此 DKIM 记录，并配置 MX、SPF 和 DMARC。"],
  queueEmpty: ["Delivery queue is empty", "投递队列为空"], retry: ["Retry now", "立即重试"], nextRetry: ["Next retry", "下次重试"], recipients: ["Recipients", "收件人"],
  quarantine: ["Spam threshold", "垃圾邮件分数阈值"], rejection: ["Rejection threshold", "拒收分数阈值"], sources: ["Active DNS blocklists", "已启用的 DNS 黑名单"],
  policyText: ["Messages at the spam threshold go to Spam. Set rejection at least two points higher, or use 0 to disable rejection. Messages are never silently discarded by score.", "达到垃圾邮件阈值的邮件进入垃圾邮件箱。拒收阈值应至少高 2 分，填 0 关闭按分数拒收。系统不会按分数静默丢信。"],
  forbidden: ["You do not have permission for this action.", "你没有执行此操作的权限。"], expired: ["Your session expired. Sign in again.", "会话已过期，请重新登录。"],
  wrong: ["Check your address, password and verification code.", "请检查邮箱地址、密码和验证码。"],
  invalid: ["Check the fields and try again.", "请检查填写的内容后重试。"], tooBig: ["The file or message is too large.", "附件或邮件过大。"], address: ["Enter valid addresses, up to 20 recipients.", "请输入有效的邮箱地址，最多 20 个收件人。"],
  rate: ["Too many requests. Try again later.", "操作过于频繁，请稍后重试。"], missing: ["This item is no longer available.", "此项目已不存在。"], conflict: ["This item already exists or changed. Refresh and retry.", "此项目已存在或已更改，请刷新后重试。"],
  quota: ["A size, storage or account limit was reached.", "已达到大小、存储或账户限制。"], core: ["Mail service unavailable. Try again shortly.", "暂时无法连接邮件服务，请稍后重试。"],
  network: ["Connection interrupted. Check your network.", "连接中断，请检查网络。"], loading: ["Loading…", "加载中…"],
  login: ["Signed in", "登录成功"], login_limited: ["Sign-in rate limited", "登录被限流"], login_failed: ["Failed sign-in", "登录失败"], new_ip: ["New sign-in address", "新 IP 登录"], started: ["Web service started", "网页服务启动"],
  submit: ["Mail submitted", "邮件提交"], submit_failed: ["Submission failed", "提交失败"], send_limited: ["Sending rate limited", "发件被限流"], otp_rejected: ["Code rejected", "验证码被拒绝"], security_failed: ["Security update denied", "安全设置更新被拒绝"],
  "admin-delete":["Account deleted","已删除账户"],"admin-edit":["Account updated","已修改账户"],"admin-create":["Account created","已创建账户"],"admin-policy":["Spam thresholds updated","已更新垃圾邮件阈值"],"admin-domain":["Domain added","已添加域名"],"admin-domain-toggle":["Domain status changed","域名状态已更改"],"admin-retry":["Delivery retried","已重试投递"],"admin-reset":["Password reset","已重置密码"],"app-add":["App password created","已创建应用密码"],"app-remove":["App password revoked","已撤销应用密码"],"otp-enable":["Two-step verification enabled","已启用两步验证"],"otp-disable":["Two-step verification disabled","已停用两步验证"],
  confirm: ["Confirm", "确认"], today: ["Today", "今天"], empty: ["Nothing here yet", "暂无内容"], confirmRemove: ["Remove this item?", "确定移除此项目？"]
}
const supported = ["en","zh"]
function detect() {
  const preference = localStorage.getItem("jh-language")
  if (supported.includes(preference)) return preference
  for (const item of navigator.languages || [navigator.language]) {
    const lang = item.toLowerCase().split("-")[0]
    if (supported.includes(lang)) return lang
  }
  return "en"
}
export let lang = detect()
export function language(value) {
  if (value) localStorage.setItem("jh-language", value)
  lang = detect()
  document.documentElement.lang = lang === "zh" ? "zh-CN" : "en"
}
export function t(key) {return strings[key]?.[lang === "zh" ? 1 : 0] ?? key}
export function theme(value) {
  if (value) localStorage.setItem("jh-theme",value)
  const selected = localStorage.getItem("jh-theme") || "system"
  document.documentElement.dataset.theme = selected
  return selected
}
language()
theme()
