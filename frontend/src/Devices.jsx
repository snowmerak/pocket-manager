import { useState } from "react"
import { ArrowRight, Cable, Copy, KeyRound, LoaderCircle, Monitor, Plug, Power, RefreshCw, RotateCw, Search, Wifi } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { StorageOverview } from "./StorageOverview"
import { Meter, Notice, Segmented, errorMessage, tiiny, useTiinyQuery } from "./shared"
import { localFormatter, t } from "./i18n"

const authOptions = [["key", "API 키"], ["password", "비밀번호"]]
const usageMetrics = [["npu", "NPU"], ["npuMemory", "NPU 메모리"], ["cpu", "CPU"], ["ram", "RAM"], ["disk", "디스크"]]

export function Devices({ onConnect, initialAddress = "" }) {
  const [devices, setDevices] = useState([])
  const [scanState, setScanState] = useState("idle")
  const [scanError, setScanError] = useState("")
  const [address, setAddress] = useState(initialAddress)
  const [method, setMethod] = useState("key")
  const [connecting, setConnecting] = useState(false)
  const [connectError, setConnectError] = useState("")

  async function scan() {
    setScanState("searching")
    setScanError("")
    try {
      setDevices(await tiiny.Scan())
    } catch (error) {
      setScanError(errorMessage(error))
    } finally {
      setScanState("done")
    }
  }

  async function connect(event) {
    event.preventDefault()
    const form = event.currentTarget
    const input = form.elements.namedItem("credential")
    const credential = input.value
    input.value = ""
    setConnecting(true)
    setConnectError("")
    try {
      onConnect(await tiiny.Connect({
        address,
        apiKey: method === "key" ? credential : "",
        password: method === "password" ? credential : "",
      }))
    } catch (error) {
      setConnectError(errorMessage(error))
    } finally {
      setConnecting(false)
    }
  }

  return (
    <>
      <div className="page-heading">
        <div>
          <h1>{t("장치")}</h1>
          <p>{t("USB-C 또는 같은 네트워크의 Tiiny를 검색하고 연결하세요.")}</p>
        </div>
      </div>
      <div className="device-toolbar">
        <Button size="lg" onClick={scan} disabled={scanState === "searching" || connecting}>
          {scanState === "searching" ? <LoaderCircle data-icon="inline-start" className="animate-spin" /> : <Search data-icon="inline-start" />}
          {scanState === "searching" ? t("장치 검색 중") : t("장치 검색")}
        </Button>
        {devices.length > 0 && <span className="quiet">{t("{0}대 발견", devices.length)}</span>}
      </div>
      {scanError && <Notice action={scan}>{scanError}</Notice>}
      <div className="device-grid">
        <section className="surface" aria-labelledby="discovered-title">
          <div className="surface-heading"><h2 id="discovered-title">{t("검색된 장치")}</h2></div>
          <div className="table-scroll">
            <table className="data-table">
              <thead><tr><th>{t("장치 이름")}</th><th>{t("IP 주소")}</th><th>{t("연결 방식")}</th><th aria-label={t("선택")} /></tr></thead>
              <tbody>
                {devices.map((device) => <DeviceRow key={device.id || device.addresses.join(",")} device={device} onSelect={setAddress} connecting={connecting} />)}
                {devices.length === 0 && (
                  <tr><td colSpan={4}>
                    <div className="empty-state discovery-empty" role="status">
                      <Monitor size={25} aria-hidden="true" />
                      <strong>{scanState === "searching" ? t("연결 가능한 장치를 찾고 있습니다") : t("검색된 장치가 없습니다")}</strong>
                      <p>{t("장치 검색을 실행하거나 IP로 직접 연결하세요.")}</p>
                    </div>
                  </td></tr>
                )}
              </tbody>
            </table>
          </div>
        </section>
        <section className="surface connect-surface" aria-labelledby="connect-title">
          <h2 id="connect-title">{t("직접 연결")}</h2>
          <form className="field-stack" onSubmit={connect} autoComplete="off">
            <label className="form-field">
              <span>{t("장치 IP")}</span>
              <Input value={address} onChange={(event) => setAddress(event.target.value)} placeholder={t("예: 192.168.0.10")} autoCapitalize="none" spellCheck={false} required disabled={connecting} />
            </label>
            <Segmented label={t("인증 방식")} options={authOptions} value={method} onChange={setMethod} disabled={connecting} />
            <label className="form-field">
              <span>{method === "key" ? t("API 키") : t("장치 비밀번호")}</span>
              <Input key={method} name="credential" type="password" placeholder={method === "key" ? t("TiinyOS의 API 키 입력") : t("Tiiny 비밀번호 입력")} autoComplete="off" required disabled={connecting} spellCheck={false} />
            </label>
            {connectError && <Notice>{connectError}</Notice>}
            <Button size="lg" type="submit" disabled={connecting}>
              {connecting ? <LoaderCircle data-icon="inline-start" className="animate-spin" /> : <Plug data-icon="inline-start" />}
              {connecting ? t("연결 중") : t("연결")}
            </Button>
          </form>
        </section>
      </div>
    </>
  )
}

function DeviceRow({ device, onSelect, connecting }) {
  const [selected, setSelected] = useState("")
  const address = device.addresses.includes(selected) ? selected : device.addresses[0]
  return (
    <tr>
      <td><strong>{device.name || "Tiiny"}</strong><small>{device.id}</small></td>
      <td>
        <select className="native-select device-addresses" aria-label={t("{0} IP 주소", device.name)} value={address} onChange={(event) => setSelected(event.target.value)} disabled={connecting}>
          {device.addresses.map((ip) => <option key={ip}>{ip}</option>)}
        </select>
      </td>
      <td><span className="transport">{device.transport === "USB-C" ? <Cable size={14} /> : <Wifi size={14} />}{device.transport || t("네트워크")}</span></td>
      <td><Button size="icon-sm" variant="ghost" aria-label={t("{0} 선택", device.name)} onClick={() => onSelect(address)} disabled={connecting}><ArrowRight /></Button></td>
    </tr>
  )
}

export function DeviceStatus({ device, active, onPowerAccepted }) {
  const status = useTiinyQuery(tiiny.Status, active, 4000)
  const power = useTiinyQuery(tiiny.PowerActions, active, 8000)
  const tasks = status.error ? [] : status.data?.tasks ?? []
  const taskCount = tasks.reduce((total, task) => total + task.count, 0)
  const utilization = localFormatter(Intl.NumberFormat, { style: "percent" })
  const taskMessage = status.error ? "장치 상태를 불러올 수 없습니다."
    : !status.data ? "장치에서 작업을 불러오고 있습니다."
      : status.data.tasksAvailable ? "실행 중인 작업이 없습니다." : "장치에서 작업 목록을 제공하지 않습니다."

  function refresh() {
    void status.refresh()
    void power.refresh()
  }

  return (
    <>
      <div className="page-heading">
        <div><h1>{t("장치")}</h1><p>{device.name}</p></div>
        <Button variant="outline" onClick={refresh}><RefreshCw data-icon="inline-start" />{t("새로고침")}</Button>
      </div>
      {status.error && <Notice action={status.refresh}>{status.error}</Notice>}
      <section className="surface metric-strip" aria-label={t("자원 사용률")}>
        {usageMetrics.map(([key, label]) => {
          const value = status.data?.metrics[key]
          return (
            <div className="metric" key={key}>
              <span>{t(label)}</span>
              <strong>{value == null ? "—" : utilization.format(value / 100)}</strong>
              <Meter label={t(label)} value={value} />
            </div>
          )
        })}
      </section>
      <StorageOverview storage={status.error ? null : status.data?.storage} error={status.data?.storageError}
        unavailable={Boolean(status.error)} onRefresh={status.refresh} />
      <div className="status-grid">
        <section className="surface" aria-labelledby="information-title">
          <div className="surface-heading"><h2 id="information-title">{t("장치 정보")}</h2></div>
          <dl className="info-list">
            <div><dt>{t("장치 이름")}</dt><dd>{device.name}</dd></div>
            <div><dt>{t("장치 IP")}</dt><dd>{device.addresses[0]}</dd></div>
            <div><dt>{t("장치 ID")}</dt><dd>{device.id}</dd></div>
            <div><dt>{t("서비스 버전")}</dt><dd>{device.version || "—"}</dd></div>
            <div><dt>{t("상태")}</dt><dd><Badge variant="secondary">{t("연결됨")}</Badge></dd></div>
            {active && device.apiKeyAvailable && <div><dt>{t("API 키")}</dt><dd><DeviceAPIKey /></dd></div>}
          </dl>
          <DevicePower device={device} power={power} onAccepted={onPowerAccepted} />
        </section>
        <section className="surface" aria-labelledby="tasks-title">
          <div className="surface-heading"><h2 id="tasks-title">{t("실행 중인 작업")}</h2>
            {!status.error && status.data?.tasksAvailable && <Badge variant="secondary">{t("작업 {0}건", taskCount)}</Badge>}
          </div>
          {!status.error && status.data?.tasksError ? <div className="surface-inset"><Notice action={status.refresh}>{status.data.tasksError}</Notice></div> : (
            <div className="table-scroll"><table className="data-table tasks-table">
              <thead><tr><th>{t("작업")}</th><th>{t("모델 ID")}</th><th>{t("시작 시각")}</th></tr></thead>
              <tbody>
                {tasks.map((task, i) => (
                  <tr key={`${task.name}:${task.model}:${task.startedAt}:${i}`}>
                    <td>{task.name || "—"}{task.count > 1 && <small>{t("동시 요청 {0}건", task.count)}</small>}</td>
                    <td>{task.model || "—"}</td>
                    <td>{formatTaskTime(task.startedAt)}</td>
                  </tr>
                ))}
                {!tasks.length && <tr><td colSpan={3} className="table-empty">{t(taskMessage)}</td></tr>}
              </tbody>
            </table></div>
          )}
        </section>
      </div>
    </>
  )
}

function DeviceAPIKey() {
  const [open, setOpen] = useState(false)

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button variant="outline" size="sm" />}>
        <KeyRound data-icon="inline-start" />{t("API 키 보기")}</DialogTrigger>
      <DialogContent showCloseButton={false}>
        <DialogHeader>
          <DialogTitle>{t("장치 API 키")}</DialogTitle>
          <DialogDescription>{t("이 키로 Tiiny API에 연결할 수 있습니다.")}</DialogDescription>
        </DialogHeader>
        {open && <DeviceAPIKeyValue />}
      </DialogContent>
    </Dialog>
  )
}

function DeviceAPIKeyValue() {
  const { data: apiKey, error, refresh } = useTiinyQuery(tiiny.RevealAPIKey, true)
  const [copyStatus, setCopyStatus] = useState("")

  async function copy() {
    try {
      await navigator.clipboard.writeText(apiKey)
      setCopyStatus("API 키를 복사했습니다.")
    } catch {
      setCopyStatus("자동으로 복사하지 못했습니다. 키를 선택해 복사하세요.")
    }
  }

  return (
    <>
      {error ? <Notice action={refresh}>{error}</Notice> : apiKey ? (
        <Input aria-label={t("장치 API 키 값")} className="font-mono" readOnly value={apiKey} onFocus={(event) => event.currentTarget.select()} />
      ) : <p className="quiet" role="status">{t("API 키를 불러오는 중입니다.")}</p>}
      {copyStatus && <p className="quiet" role="status">{t(copyStatus)}</p>}
      <DialogFooter>
        <DialogClose render={<Button variant="outline" />}>{t("닫기")}</DialogClose>
        <Button onClick={copy} disabled={!apiKey}><Copy data-icon="inline-start" />{t("복사")}</Button>
      </DialogFooter>
    </>
  )
}

function formatTaskTime(value) {
  const timestamp = Date.parse(value)
  if (!Number.isFinite(timestamp)) return "—"
  const taskTime = localFormatter(Intl.DateTimeFormat, { dateStyle: "short", timeStyle: "medium" })
  return <time dateTime={value}>{taskTime.format(timestamp)}</time>
}

function DevicePower({ device, power, onAccepted }) {
  const [action, setAction] = useState("")
  const [pending, setPending] = useState(false)
  const [error, setError] = useState("")
  const restart = action === "restart"
  const label = restart ? t("재시작") : t("종료")
  const canRestart = !power.error && power.data?.restart
  const canShutdown = !power.error && power.data?.shutdown

  function select(nextAction) {
    setAction(nextAction)
    setError("")
  }

  async function submit() {
    if (!action || pending) return
    setPending(true)
    setError("")
    try {
      await tiiny.ChangePower(action)
      onAccepted(action)
    } catch (error) {
      setError(errorMessage(error))
      void power.refresh()
    } finally {
      setPending(false)
    }
  }

  return (
    <div className="surface-inset device-power">
      <div className="toolbar-actions" role="group" aria-label={t("장치 전원")}>
        <Button variant="outline" onClick={() => select("restart")} disabled={!canRestart || pending}>
          <RotateCw data-icon="inline-start" />{t("장치 재시작")}</Button>
        <Button variant="destructive" onClick={() => select("shutdown")} disabled={!canShutdown || pending}>
          <Power data-icon="inline-start" />{t("장치 종료")}</Button>
      </div>
      {power.error && <Notice action={power.refresh}>{power.error}</Notice>}
      {power.data && !power.error && !canRestart && !canShutdown && <p className="quiet">{t("현재 장치에서 전원 제어를 사용할 수 없습니다.")}</p>}
      <Dialog open={Boolean(action)} onOpenChange={(open) => { if (!open && !pending) select("") }}>
        <DialogContent showCloseButton={false}>
          <DialogHeader>
            <DialogTitle>{restart ? t("장치 재시작") : t("장치 종료")}</DialogTitle>
            <DialogDescription>{restart
              ? t("‘{0}’ 장치를 재시작하면 실행 중인 작업과 연결이 끊깁니다.", device.name)
              : t("‘{0}’ 장치를 종료하면 실행 중인 작업과 연결이 끊깁니다.", device.name)}</DialogDescription>
          </DialogHeader>
          {error && <Notice>{error}</Notice>}
          <DialogFooter>
            <Button variant="outline" onClick={() => select("")} disabled={pending}>{t("취소")}</Button>
            <Button variant="destructive" onClick={submit} disabled={pending || (action === "restart" ? !canRestart : !canShutdown)}>
              {pending && <LoaderCircle data-icon="inline-start" className="animate-spin" />}
              {pending ? t("요청 중") : label}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}
