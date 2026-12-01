import { useState } from "react"
import { ArrowRight, Cable, LoaderCircle, Monitor, Plug, RefreshCw, Search, Wifi } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Meter, Notice, Segmented, errorMessage, tiiny, useTiinyQuery } from "./shared"

const authOptions = [["key", "API 키"], ["password", "비밀번호"]]
const usageMetrics = [["npu", "NPU"], ["npuMemory", "NPU 메모리"], ["cpu", "CPU"], ["ram", "RAM"], ["disk", "디스크"]]

export function Devices({ onConnect }) {
  const [devices, setDevices] = useState([])
  const [scanState, setScanState] = useState("idle")
  const [scanError, setScanError] = useState("")
  const [address, setAddress] = useState("")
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
          <h1>장치</h1>
          <p>USB-C 또는 같은 네트워크의 Tiiny를 검색하고 연결하세요.</p>
        </div>
      </div>
      <div className="device-toolbar">
        <Button size="lg" onClick={scan} disabled={scanState === "searching" || connecting}>
          {scanState === "searching" ? <LoaderCircle data-icon="inline-start" className="animate-spin" /> : <Search data-icon="inline-start" />}
          {scanState === "searching" ? "장치 검색 중" : "장치 검색"}
        </Button>
        {devices.length > 0 && <span className="quiet">{devices.length}대 발견</span>}
      </div>
      {scanError && <Notice action={scan}>{scanError}</Notice>}
      <div className="device-grid">
        <section className="surface" aria-labelledby="discovered-title">
          <div className="surface-heading"><h2 id="discovered-title">검색된 장치</h2></div>
          <div className="table-scroll">
            <table className="data-table">
              <thead><tr><th>장치 이름</th><th>IP 주소</th><th>연결 방식</th><th aria-label="선택" /></tr></thead>
              <tbody>
                {devices.map((device) => <DeviceRow key={device.id || device.addresses.join(",")} device={device} onSelect={setAddress} connecting={connecting} />)}
                {devices.length === 0 && (
                  <tr><td colSpan={4}>
                    <div className="empty-state discovery-empty" role="status">
                      <Monitor size={25} aria-hidden="true" />
                      <strong>{scanState === "searching" ? "연결 가능한 장치를 찾고 있습니다" : "검색된 장치가 없습니다"}</strong>
                      <p>장치 검색을 실행하거나 IP로 직접 연결하세요.</p>
                    </div>
                  </td></tr>
                )}
              </tbody>
            </table>
          </div>
        </section>
        <section className="surface connect-surface" aria-labelledby="connect-title">
          <h2 id="connect-title">직접 연결</h2>
          <form className="field-stack" onSubmit={connect} autoComplete="off">
            <label className="form-field">
              <span>장치 IP</span>
              <Input value={address} onChange={(event) => setAddress(event.target.value)} placeholder="예: 192.168.0.10" autoCapitalize="none" spellCheck={false} required disabled={connecting} />
            </label>
            <Segmented label="인증 방식" options={authOptions} value={method} onChange={setMethod} disabled={connecting} />
            <label className="form-field">
              <span>{method === "key" ? "API 키" : "장치 비밀번호"}</span>
              <Input key={method} name="credential" type="password" placeholder={method === "key" ? "TiinyOS의 API 키 입력" : "Tiiny 비밀번호 입력"} autoComplete="off" required disabled={connecting} spellCheck={false} />
            </label>
            {connectError && <Notice>{connectError}</Notice>}
            <Button size="lg" type="submit" disabled={connecting}>
              {connecting ? <LoaderCircle data-icon="inline-start" className="animate-spin" /> : <Plug data-icon="inline-start" />}
              {connecting ? "연결 중" : "연결"}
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
        <select className="native-select device-addresses" aria-label={`${device.name} IP 주소`} value={address} onChange={(event) => setSelected(event.target.value)} disabled={connecting}>
          {device.addresses.map((ip) => <option key={ip}>{ip}</option>)}
        </select>
      </td>
      <td><span className="transport">{device.transport === "USB-C" ? <Cable size={14} /> : <Wifi size={14} />}{device.transport || "네트워크"}</span></td>
      <td><Button size="icon-sm" variant="ghost" aria-label={`${device.name} 선택`} onClick={() => onSelect(address)} disabled={connecting}><ArrowRight /></Button></td>
    </tr>
  )
}

export function DeviceStatus({ device, active }) {
  const status = useTiinyQuery(tiiny.Status, active, 4000)
  const tasks = status.data?.tasks ?? []
  const taskMessage = status.error ? "장치 상태를 불러올 수 없습니다."
    : !status.data ? "장치에서 작업을 불러오고 있습니다."
      : status.data.tasksAvailable ? "실행 중인 작업이 없습니다." : "장치에서 작업 목록을 제공하지 않습니다."
  return (
    <>
      <div className="page-heading">
        <div><h1>장치</h1><p>{device.name}</p></div>
        <Button variant="outline" onClick={status.refresh}><RefreshCw data-icon="inline-start" />새로고침</Button>
      </div>
      {status.error && <Notice action={status.refresh}>{status.error}</Notice>}
      <section className="surface metric-strip" aria-label="자원 사용률">
        {usageMetrics.map(([key, label]) => {
          const value = status.data?.metrics[key]
          return (
            <div className="metric" key={key}>
              <span>{label}</span>
              <strong>{value == null ? "—" : `${Math.round(value)}%`}</strong>
              <Meter label={label} value={value} />
            </div>
          )
        })}
      </section>
      <div className="status-grid">
        <section className="surface" aria-labelledby="information-title">
          <div className="surface-heading"><h2 id="information-title">장치 정보</h2></div>
          <dl className="info-list">
            <div><dt>장치 이름</dt><dd>{device.name}</dd></div>
            <div><dt>장치 IP</dt><dd>{device.addresses[0]}</dd></div>
            <div><dt>장치 ID</dt><dd>{device.id}</dd></div>
            <div><dt>서비스 버전</dt><dd>{device.version || "—"}</dd></div>
            <div><dt>상태</dt><dd><Badge variant="secondary">연결됨</Badge></dd></div>
          </dl>
        </section>
        <section className="surface" aria-labelledby="tasks-title">
          <div className="surface-heading"><h2 id="tasks-title">실행 중인 작업{status.data?.tasksAvailable ? ` (${tasks.length})` : ""}</h2></div>
          {status.data?.tasksError ? <div className="surface-inset"><Notice action={status.refresh}>{status.data.tasksError}</Notice></div> : (
            <div className="table-scroll"><table className="data-table">
              <thead><tr><th>작업</th><th>모델 ID</th></tr></thead>
              <tbody>
                {tasks.map((task, i) => <tr key={`${task.name}:${task.model}:${i}`}><td>{task.name || "—"}</td><td>{task.model || "—"}</td></tr>)}
                {!tasks.length && <tr><td colSpan={2} className="table-empty">{taskMessage}</td></tr>}
              </tbody>
            </table></div>
          )}
        </section>
      </div>
    </>
  )
}
