import { Notice, formatStorageSize } from "./shared"
import { t } from "./i18n"

const categories = new Map([
  ["LLM", ["모델", "models"]],
  ["Agent", ["에이전트", "agents"]],
  ["System", ["시스템", "system"]],
  ["Other Dockers", ["기타 컨테이너", "containers"]],
])

function storageSegments(storage) {
  const details = (storage.categories ?? []).filter(({ bytes }) => bytes > 0)
  const classified = details.reduce((total, entry) => total + entry.bytes, 0)
  const segments = classified <= storage.usedBytes ? details.map(({ name, bytes }) => {
    const [label, color] = categories.get(name) ?? [name, "used"]
    return { label, bytes, color }
  }) : []
  const detailedBytes = classified <= storage.usedBytes ? classified : 0
  if (detailedBytes < storage.usedBytes) {
    segments.push({ label: detailedBytes ? "미분류 사용량" : "사용 중", bytes: storage.usedBytes - detailedBytes, color: "used" })
  }
  const unused = storage.totalBytes - storage.usedBytes
  const available = storage.availableBytes
  if (available == null || available > unused) {
    if (unused > 0) segments.push({ label: "미사용", bytes: unused, color: "available" })
  } else {
    if (available > 0) segments.push({ label: "사용 가능", bytes: available, color: "available" })
    if (unused > available) segments.push({ label: "미분류 공간", bytes: unused - available, color: "unaccounted" })
  }
  return segments
}

export function StorageOverview({ storage, error, unavailable, onRefresh }) {
  const segments = storage ? storageSegments(storage) : []

  return (
    <section className="surface storage-overview" aria-labelledby="storage-title">
      <div className="surface-heading">
        <h2 id="storage-title">{t("스토리지")}</h2>
        {storage && <span className="quiet">{t("전체")} {formatStorageSize(storage.totalBytes)}</span>}
      </div>
      <div className="surface-inset storage-body">
        {error ? <Notice action={onRefresh}>{error}</Notice> : storage ? (
          <>
            <div className="storage-summary">
              <span>{t("사용 중")} <strong>{formatStorageSize(storage.usedBytes)}</strong></span>
              <span>{t("사용 가능")} <strong>{formatStorageSize(storage.availableBytes)}</strong></span>
            </div>
            <div className="storage-bar" aria-hidden="true">
              {segments.map(({ label, bytes, color }, index) => (
                <span key={`${label}:${index}`} className={`storage-color-${color}`} style={{ width: `${bytes / storage.totalBytes * 100}%` }} />
              ))}
            </div>
            <dl className="storage-legend">
              {segments.map(({ label, bytes, color }, index) => (
                <div key={`${label}:${index}`}>
                  <dt><span className={`storage-color-${color}`} aria-hidden="true" />{t(label)}</dt>
                  <dd>{formatStorageSize(bytes)}</dd>
                </div>
              ))}
            </dl>
          </>
        ) : <p className="quiet">{unavailable ? t("스토리지 상태를 불러올 수 없습니다.") : t("스토리지 상태를 확인하고 있습니다.")}</p>}
      </div>
    </section>
  )
}
