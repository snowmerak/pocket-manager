import { useCallback, useState } from "react"
import { RefreshCw } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { t } from "./i18n"
import { Notice, errorMessage, tiiny, useTiinyQuery } from "./shared"

const accountActions = {
  initialize: ["장치 초기 설정", "USB-C로 연결된 새 Tiiny의 사용자 이름과 비밀번호를 설정합니다."],
  recover: ["비밀번호 재설정", "장치에 연결된 복구 이메일로 코드를 받아 새 비밀번호를 설정합니다."],
  username: ["사용자 이름 변경", "장치 계정에 표시되는 이름을 바꿉니다."],
  password: ["비밀번호 변경", "비밀번호를 변경하면 새 비밀번호로 다시 연결해야 합니다."],
  bind: ["복구 이메일 연결", "이메일 인증을 완료하면 비밀번호 복구에 사용할 수 있습니다."],
  update: ["복구 이메일 변경", "현재 장치 비밀번호를 확인하고 새 주소를 인증합니다."],
  unbind: ["복구 이메일 해제", "연결을 해제하면 이 장치에서 이메일로 비밀번호를 복구할 수 없습니다."],
}

export function DisconnectedAccount({ address, disabled, onDone }) {
  const [mode, setMode] = useState("")
  const [target, setTarget] = useState("")
  const available = address.trim() && !disabled

  function open(mode) {
    setTarget(address.trim())
    setMode(mode)
  }

  return (
    <div className="toolbar-actions account-entry">
      <Button variant="ghost" size="sm" disabled={!available} onClick={() => open("initialize")}>{t(accountActions.initialize[0])}</Button>
      <Button variant="ghost" size="sm" disabled={!available} onClick={() => open("recover")}>{t(accountActions.recover[0])}</Button>
      {mode && <SetupAccountDialog mode={mode} address={target} onClose={() => setMode("")} onDone={() => {
        setMode("")
        onDone(mode)
      }} />}
    </div>
  )
}

function SetupAccountDialog({ mode, address, onClose, onDone }) {
  const request = useCallback(() => tiiny.AccountSetup(address), [address])
  const account = useTiinyQuery(request, true)
  const ready = !account.error && account.data && (mode === "initialize" ? account.data.uninitialized : account.data.email && !account.data.uninitialized)
  if (ready) {
    return <AccountForm mode={mode} address={address} account={account.data} onClose={onClose} onDone={onDone} />
  }
  return (
    <Dialog open onOpenChange={open => { if (!open) onClose() }}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t(accountActions[mode][0])}</DialogTitle>
          <DialogDescription>{t(accountActions[mode][1])}</DialogDescription>
        </DialogHeader>
        {account.error ? <Notice action={account.refresh}>{account.error}</Notice> : <p className="quiet" role="status">
          {account.data ? t(mode === "initialize" ? "이 장치는 이미 초기 설정을 마쳤습니다." : "이 장치에는 복구 이메일이 연결되어 있지 않습니다.")
            : t("장치 계정 상태를 확인하고 있습니다.")}
        </p>}
      </DialogContent>
    </Dialog>
  )
}

export function DeviceAccount({ active, onPasswordChanged }) {
  const account = useTiinyQuery(tiiny.Account, active)
  const [mode, setMode] = useState("")
  const [saved, setSaved] = useState(false)
  const data = account.data

  function open(mode) {
    setSaved(false)
    setMode(mode)
  }

  return (
    <section className="surface device-account" aria-labelledby="account-title">
      <div className="surface-heading management-heading">
        <h2 id="account-title">{t("장치 계정")}</h2>
        <Button variant="outline" size="icon-sm" aria-label={t("새로고침")} disabled={account.loading} onClick={account.refresh}><RefreshCw /></Button>
      </div>
      {account.error ? <div className="surface-inset"><Notice action={account.refresh}>{account.error}</Notice></div> : data ? (
        <>
          <dl className="info-list">
            <div><dt>{t("사용자 이름")}</dt><dd>{data.username || "—"}</dd></div>
            <div><dt>{t("복구 이메일")}</dt><dd>{data.email || t("연결 안됨")}</dd></div>
          </dl>
          <div className="surface-inset management-stack">
            <div className="toolbar-actions">
              <Button variant="outline" onClick={() => open("username")}>{t(accountActions.username[0])}</Button>
              <Button variant="outline" onClick={() => open("password")}>{t(accountActions.password[0])}</Button>
              <Button variant="outline" onClick={() => open(data.email ? "update" : "bind")}>{t(accountActions[data.email ? "update" : "bind"][0])}</Button>
              {data.email && <Button variant="ghost" onClick={() => open("unbind")}>{t(accountActions.unbind[0])}</Button>}
            </div>
            {saved && <p className="quiet" role="status">{t("장치 계정 정보를 변경했습니다.")}</p>}
          </div>
          {mode && <AccountForm mode={mode} account={data} onClose={() => setMode("")} onDone={() => {
            setMode("")
            if (mode === "password") onPasswordChanged()
            else {
              setSaved(true)
              void account.refresh()
            }
          }} />}
        </>
      ) : <p className="surface-inset quiet" role="status">{t("장치 계정 상태를 확인하고 있습니다.")}</p>}
    </section>
  )
}

function AccountForm({ mode, address = "", account, onClose, onDone }) {
  const [useEmail, setUseEmail] = useState(false)
  const [sent, setSent] = useState("")
  const [pending, setPending] = useState(false)
  const [error, setError] = useState("")
  const initializing = mode === "initialize"
  const recovering = mode === "recover"
  const removingEmail = mode === "unbind"
  const needEmail = (initializing && useEmail) || ["bind", "update", "unbind", "recover"].includes(mode)
  const needPassword = initializing || recovering || mode === "password"
  const [title, description] = accountActions[mode]

  async function run(action) {
    if (pending) return false
    setPending(true)
    setError("")
    try {
      await action()
      return true
    } catch (error) {
      setError(errorMessage(error))
      return false
    } finally {
      setPending(false)
    }
  }

  async function sendCode(event) {
    const fields = event.currentTarget.form.elements
    const input = fields.namedItem("email")
    const current = fields.namedItem("current")
    if (input && !input.reportValidity() || current && !current.reportValidity()) return
    const email = removingEmail ? account.email : input.value.trim()
    const password = current?.value ?? ""
    if (current) current.value = ""
    if (await run(() => tiiny.SendAccountCode(address, mode, email, password))) setSent(email)
  }

  async function submit(event) {
    event.preventDefault()
    if (needEmail && !sent) return
    const fields = new FormData(event.currentTarget)
    const password = fields.get("password")
    if (needPassword && password !== fields.get("confirm")) {
      setError("새 비밀번호가 일치하지 않습니다.")
      return
    }
    const code = fields.get("code") ?? ""
    const username = fields.get("username")
    const email = needEmail ? sent : ""
    const action = () => {
      switch (mode) {
        case "initialize": return tiiny.InitializeAccount(address, username, password, email, code)
        case "recover": return tiiny.RecoverPassword(address, email, code, password)
        case "username": return tiiny.ChangeUsername(username)
        case "password": return tiiny.ChangePassword(fields.get("current"), password)
        default: return tiiny.ChangeAccountEmail(mode, email, code)
      }
    }
    for (const input of event.currentTarget.querySelectorAll('input[type="password"]')) input.value = ""
    if (await run(action)) onDone()
  }

  return (
    <Dialog open onOpenChange={open => { if (!open && !pending) onClose() }}>
      <DialogContent showCloseButton={false} className="management-dialog">
        <form className="field-stack" onSubmit={submit} autoComplete="off">
          <DialogHeader><DialogTitle>{t(title)}</DialogTitle><DialogDescription>{t(description)}</DialogDescription></DialogHeader>
          {address && <p className="quiet">{address}</p>}
          {(mode === "username" || initializing) && <label className="form-field">{t("사용자 이름")}
            <Input name="username" defaultValue={account.username} disabled={pending} required />
          </label>}
          {initializing && <label className="management-check">
            <input type="checkbox" checked={useEmail} disabled={pending} onChange={event => {
              setUseEmail(event.target.checked)
              setSent("")
              setError("")
            }} />{t("복구 이메일 사용")}
          </label>}
          {(mode === "password" || mode === "update" && !sent) && <label className="form-field">{t("현재 비밀번호")}
            <Input name="current" type="password" autoComplete="current-password" disabled={pending} required />
          </label>}
          {needEmail && (
            <>
              {removingEmail ? <p className="quiet">{account.email}</p> : <label className="form-field">
                {t(recovering ? "복구 이메일" : mode === "update" ? "새 이메일 주소" : "이메일 주소")}
                <Input name="email" type="email" defaultValue={recovering && !account.email.includes("*") ? account.email : ""}
                  readOnly={Boolean(sent)} disabled={pending} autoCapitalize="none" spellCheck={false} required />
              </label>}
              {sent ? <label className="form-field">{t("이메일 인증 코드")}
                <Input name="code" autoComplete="one-time-code" disabled={pending} required />
              </label> : <Button type="button" variant="outline" disabled={pending} onClick={sendCode}>
                {pending ? t("요청 중") : t("인증 코드 보내기")}
              </Button>}
              {sent && <div className="toolbar-actions">
                <span className="quiet" role="status">{t("이메일 인증 코드를 보냈습니다.")}</span>
                <Button type="button" variant="ghost" size="sm" disabled={pending} onClick={() => { setSent(""); setError("") }}>{t("돌아가기")}</Button>
              </div>}
            </>
          )}
          {needPassword && <>
            <label className="form-field">{t(initializing ? "장치 비밀번호" : "새 비밀번호")}
              <Input name="password" type="password" autoComplete="new-password" disabled={pending} required />
            </label>
            <label className="form-field">{t("비밀번호 확인")}
              <Input name="confirm" type="password" autoComplete="new-password" disabled={pending} required />
            </label>
          </>}
          {error && <Notice>{error}</Notice>}
          <DialogFooter>
            <Button type="button" variant="outline" disabled={pending} onClick={onClose}>{t("취소")}</Button>
            <Button type="submit" variant={removingEmail ? "destructive" : "default"} disabled={pending || needEmail && !sent}>
              {pending ? t("요청 중") : t(removingEmail ? "복구 이메일 해제" : "저장")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
