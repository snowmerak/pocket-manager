import { useEffect, useState } from "react"
import { RefreshCw } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { t } from "./i18n"
import { Meter, Notice, errorMessage, tiiny, useTiinyQuery } from "./shared"

const firmwareStates = {
  IDLE: "대기 중",
  DOWNLOADING: "다운로드 중",
  PREPARING: "설치 준비 중",
  PREPARED: "설치 준비 완료",
  UPGRADING: "설치 중",
  INSTALLING: "설치 중",
  SUCCESS: "업데이트 완료",
  FAILED: "실패",
  ERROR: "실패",
  AWAITING_REBOOT: "재시작 필요",
  BUSY: "처리 중",
  PAUSED: "일시 정지",
}
const firmwareIdle = new Set(["IDLE", "SUCCESS", "FAILED", "ERROR"])

export function DeviceMaintenance({ active, version, onVersion }) {
  return (
    <div className="status-grid">
      <WifiPanel active={active} />
      <FirmwarePanel active={active} version={version} onVersion={onVersion} />
    </div>
  )
}

function WifiPanel({ active }) {
  const status = useTiinyQuery(tiiny.WifiStatus, active, 8000)
  const [networks, setNetworks] = useState(null)
  const [network, setNetwork] = useState("")
  const [confirmation, setConfirmation] = useState("")
  const [pending, setPending] = useState(false)
  const [error, setError] = useState("")
  const [notice, setNotice] = useState("")
  const data = status.data
  const enabled = !status.error && data?.enabled

  async function run(action, message) {
    if (pending) return
    setPending(true)
    setError("")
    setNotice("")
    try {
      await action()
      if (message) {
        setConfirmation("")
        setNotice(message)
        void status.refresh()
      }
    } catch (error) {
      setError(errorMessage(error))
    } finally {
      setPending(false)
    }
  }

  async function scan() {
    await run(async () => {
      const next = await tiiny.WifiNetworks()
      setNetworks(next)
      setNetwork(previous => next.some(item => item.name === previous) ? previous : next[0]?.name ?? "")
    })
  }

  function connect(event) {
    event.preventDefault()
    if (!network || pending) return
    const input = event.currentTarget.elements.namedItem("password")
    const password = input.value
    input.value = ""
    void run(() => tiiny.ConnectWifi(network, password), "Wi-Fi 연결을 요청했습니다.")
  }

  function changeConnection() {
    const action = confirmation === "disable" ? () => tiiny.SetWifiEnabled(false) : tiiny.DisconnectWifi
    void run(action, "Wi-Fi 변경을 요청했습니다.")
  }

  return (
    <section className="surface" aria-labelledby="wifi-title">
      <div className="surface-heading management-heading">
        <h2 id="wifi-title">Wi-Fi</h2>
        <Button size="icon-sm" variant="outline" aria-label={t("새로고침")} disabled={status.loading || pending} onClick={status.refresh}><RefreshCw /></Button>
      </div>
      {status.error ? <div className="surface-inset"><Notice action={status.refresh}>{status.error}</Notice></div> : data && (
        <>
          <dl className="info-list">
            <div><dt>{t("상태")}</dt><dd><Badge variant="secondary">{data.enabled ? t("켜짐") : t("꺼짐")}</Badge></dd></div>
            <div><dt>{t("연결된 네트워크")}</dt><dd>{data.connected ? data.name || "—" : t("연결 안됨")}</dd></div>
            {data.address && data.connected && <div><dt>{t("IP 주소")}</dt><dd>{data.address}</dd></div>}
          </dl>
          <div className="surface-inset management-stack">
            <div className="toolbar-actions">
              <Button variant="outline" disabled={pending} onClick={() => {
                if (enabled) { setError(""); setConfirmation("disable") }
                else void run(() => tiiny.SetWifiEnabled(true), "Wi-Fi 변경을 요청했습니다.")
              }}>{enabled ? t("Wi-Fi 끄기") : t("Wi-Fi 켜기")}</Button>
              <Button variant="outline" disabled={!enabled || pending} onClick={scan}>{t("네트워크 검색")}</Button>
              {enabled && data.connected && <Button variant="ghost" disabled={pending} onClick={() => {
                setError("")
                setConfirmation("disconnect")
              }}>{t("Wi-Fi 연결 해제")}</Button>}
            </div>
            {enabled && networks?.length > 0 && (
              <form className="field-stack" onSubmit={connect} autoComplete="off">
                <label className="form-field">{t("네트워크")}
                  <select className="native-select" value={network} onChange={event => setNetwork(event.target.value)} required disabled={pending}>
                    {networks.map(item => <option key={item.name} value={item.name}>{item.name}</option>)}
                  </select>
                </label>
                <label className="form-field">{t("Wi-Fi 비밀번호")}
                  <Input name="password" type="password" autoComplete="new-password" disabled={pending} />
                </label>
                <Button type="submit" disabled={!network || pending}>{pending ? t("요청 중") : t("연결")}</Button>
              </form>
            )}
            {enabled && networks?.length === 0 && <p className="quiet">{t("검색된 네트워크가 없습니다.")}</p>}
            {notice && <p className="quiet" role="status">{t(notice)}</p>}
            {error && !confirmation && <Notice>{error}</Notice>}
          </div>
        </>
      )}
      <MaintenanceConfirmation open={Boolean(confirmation)} pending={pending} error={error}
        title={t(confirmation === "disable" ? "Wi-Fi 끄기" : "Wi-Fi 연결 해제")}
        description={t("이 장치에 Wi-Fi로 연결 중이면 앱 연결이 끊길 수 있습니다.")}
        onClose={() => setConfirmation("")} onConfirm={changeConnection} />
    </section>
  )
}

function FirmwarePanel({ active, version, onVersion }) {
  const status = useTiinyQuery(tiiny.FirmwareStatus, active, 2500)
  const [versions, setVersions] = useState(null)
  const [selected, setSelected] = useState("")
  const [confirmation, setConfirmation] = useState(null)
  const [pending, setPending] = useState(false)
  const [notice, setNotice] = useState("")
  const [error, setError] = useState("")
  const data = status.data
  const current = data?.currentVersion
  const canPrepare = data?.supported && firmwareIdle.has(data.state) && !status.error
  const prepared = !status.error && data?.state === "PREPARED" ? data.targetVersion : ""
  useEffect(() => { if (current) onVersion(current) }, [current, onVersion])

  async function run(action, message) {
    if (pending) return
    setPending(true)
    setError("")
    setNotice("")
    try {
      await action()
      setConfirmation(null)
      if (message) setNotice(message)
      void status.refresh()
    } catch (error) {
      setError(errorMessage(error))
    } finally {
      setPending(false)
    }
  }

  function check() {
    void run(async () => {
      const options = await tiiny.CheckFirmware()
      setVersions(options)
      setSelected(options[0] ?? "")
    })
  }

  return (
    <section className="surface" aria-labelledby="firmware-title">
      <div className="surface-heading management-heading">
        <h2 id="firmware-title">{t("펌웨어")}</h2>
        <Button size="icon-sm" variant="outline" aria-label={t("새로고침")} disabled={status.loading || pending} onClick={status.refresh}><RefreshCw /></Button>
      </div>
      <dl className="info-list">
        <div><dt>{t("현재 버전")}</dt><dd>{current || version || "—"}</dd></div>
        {data?.supported && <div><dt>{t("상태")}</dt><dd>{t(firmwareStates[data.state] ?? data.state)}</dd></div>}
        {data?.targetVersion && <div><dt>{t("대상 버전")}</dt><dd>{data.targetVersion}</dd></div>}
      </dl>
      <div className="surface-inset management-stack">
        {status.error && <Notice action={status.refresh}>{status.error}</Notice>}
        {data && !data.supported && !status.error && <p className="quiet">{t("이 연결에서는 펌웨어 업데이트 서비스에 접속할 수 없습니다.")}</p>}
        {data?.progress != null && <Meter label={t("업데이트 진행률")} value={Math.min(100, Math.max(0, data.progress))} />}
        <div className="toolbar-actions">
          <Button variant="outline" disabled={!canPrepare || pending} onClick={check}>{t("업데이트 확인")}</Button>
          {prepared && <Button disabled={pending} onClick={() => {
            setError("")
            setConfirmation({ version: prepared, restart: false })
          }}>{t("설치")}</Button>}
          {data?.restartReady && !status.error && <Button disabled={pending} onClick={() => {
            setError("")
            setConfirmation({ version: data.targetVersion, restart: true })
          }}>{t("장치 재시작")}</Button>}
        </div>
        {versions?.length > 0 && canPrepare && (
          <form className="field-stack" onSubmit={event => {
            event.preventDefault()
            void run(async () => {
              await tiiny.PrepareFirmware(selected)
              setVersions(null)
            }, "펌웨어 다운로드 준비를 요청했습니다.")
          }}>
            <label className="form-field">{t("대상 버전")}
              <select className="native-select" value={selected} onChange={event => setSelected(event.target.value)} required disabled={pending}>
                {versions.map(item => <option key={item} value={item}>{item}</option>)}
              </select>
            </label>
            <Button type="submit" disabled={!selected || pending}>{pending ? t("요청 중") : t("다운로드 준비")}</Button>
          </form>
        )}
        {versions?.length === 0 && <p className="quiet" role="status">{t("설치할 수 있는 업데이트가 없습니다.")}</p>}
        {notice && <p className="quiet" role="status">{t(notice)}</p>}
        {error && !confirmation && <Notice>{error}</Notice>}
      </div>
      <MaintenanceConfirmation open={Boolean(confirmation)} pending={pending} error={error}
        title={t(confirmation?.restart ? "장치 재시작" : "펌웨어 설치")}
        description={confirmation?.restart ? t("펌웨어 적용을 마치기 위해 장치를 재시작합니다.")
          : t("{0} 버전을 설치합니다. 완료될 때까지 전원을 유지하세요.", confirmation?.version)}
        onClose={() => setConfirmation(null)}
        onConfirm={() => {
          if (confirmation?.restart) void run(() => tiiny.RestartFirmware(confirmation.version), "재시작 요청을 보냈습니다. 장치가 켜지면 다시 연결하세요.")
          else if (confirmation) void run(() => tiiny.ApplyFirmware(confirmation.version), "설치를 요청했습니다. 장치가 재시작하는 동안 연결이 끊길 수 있습니다.")
        }} />
    </section>
  )
}

function MaintenanceConfirmation({ open, pending, error, title, description, onClose, onConfirm }) {
  return (
    <Dialog open={open} onOpenChange={value => { if (!value && !pending) onClose() }}>
      <DialogContent showCloseButton={false}>
        <DialogHeader><DialogTitle>{title}</DialogTitle><DialogDescription>{description}</DialogDescription></DialogHeader>
        {error && <Notice>{error}</Notice>}
        <DialogFooter>
          <Button variant="outline" disabled={pending} onClick={onClose}>{t("취소")}</Button>
          <Button variant="destructive" disabled={pending} onClick={onConfirm}>{pending ? t("요청 중") : t("확인")}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
