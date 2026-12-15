import {boundURL} from "./session";
import React from "react";

type Task = {
  id: string;
  title: string;
  status: string;
  recipient?: string;
  readAt?: string;approvedAt?:string;
  versions: unknown[]; versionCount?:number;
};

type InboxProps = {
  tasks: Task[];
  me: string;
  onRead: (id: string) => void;
};

const styles: Record<string, React.CSSProperties> = {
  panel: {
    fontFamily: "inherit",
    background: "#fbf6ee",
    color: "#3b2f25",
    border: "1px solid #e6d8c3",
    borderRadius: 12,
    padding: "1.25rem 1.5rem",
    maxWidth: 640,
    boxShadow: "0 2px 10px rgba(120, 80, 40, 0.08)",
  },
  header: {
    display: "flex",
    alignItems: "baseline",
    justifyContent: "space-between",
    borderBottom: "1px solid #e6d8c3",
    paddingBottom: "0.75rem",
    marginBottom: "0.75rem",
  },
  title: { margin: 0, fontSize: "1.35rem", fontWeight: 600, color: "#5a3a22" },
  count: { margin: 0, fontSize: "0.95rem", color: "#8a6a4f" },
  badge: {
    display: "inline-block",
    minWidth: "1.6em",
    padding: "0 0.45em",
    marginLeft: "0.35em",
    borderRadius: 999,
    background: "#b5653a",
    color: "#fffaf3",
    textAlign: "center",
    fontWeight: 600,
  },
  list: { listStyle: "none", margin: 0, padding: 0 },
  item: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: "1rem",
    padding: "0.75rem 0.5rem",
    borderBottom: "1px dashed #eadcc8",
  },
  itemTitle: { margin: 0, fontSize: "1.05rem" },
  meta: { margin: "0.2rem 0 0", fontSize: "0.85rem", color: "#8a6a4f" },
  actions: { display: "flex", gap: "0.5rem", flexShrink: 0 },
  link: {
    color: "#fffaf3",
    background: "#8c4a2f",
    textDecoration: "none",
    padding: "0.35rem 0.8rem",
    borderRadius: 6,
    fontSize: "0.9rem",
  },
  button: {
    fontFamily: "inherit",
    fontSize: "0.9rem",
    color: "#8c4a2f",
    background: "transparent",
    border: "1px solid #c9a27e",
    borderRadius: 6,
    padding: "0.35rem 0.8rem",
    cursor: "pointer",
  },
  empty: { margin: "1rem 0", color: "#8a6a4f", textAlign: "center" },
};

function formatTime(value?: string): string {
  if (!value) return "";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return value;
  return d.toLocaleString("zh-CN", { hour12: false });
}

export default function Inbox({ tasks, me, onRead }: InboxProps) {
  const items = tasks
    .map((task, index) => ({ task, index }))
    .filter(({ task }) => task.status === "delivered" && task.recipient === me)
    .sort((a, b) => {
      const aUnread = a.task.readAt ? 1 : 0;
      const bUnread = b.task.readAt ? 1 : 0;
      if (aUnread !== bUnread) return aUnread - bUnread;
      return (b.task.approvedAt||"").localeCompare(a.task.approvedAt||"") || a.index-b.index;
    })
    .map(({ task }) => task);

  const unreadCount = items.filter((t) => !t.readAt).length;

  return (
    <section style={styles.panel} aria-labelledby="inbox-heading">
      <header style={styles.header}>
        <h2 id="inbox-heading" style={styles.title}>
          站内交付通知
        </h2>
        <p style={styles.count} aria-live="polite">
          未读
          <span style={styles.badge} aria-label={`${unreadCount} 条未读`}>
            {unreadCount}
          </span>
          <span> / 共 {items.length} 条</span>
        </p>
      </header>

      {items.length === 0 ? (
        <p style={styles.empty}>暂无交付通知</p>
      ) : (
        <ul style={styles.list}>
          {items.map((task) => {
            const unread = !task.readAt;
            return (
              <li
                key={task.id}
                style={{
                  ...styles.item,
                  background: unread ? "#f6ead8" : "transparent",
                }}
              >
                <article aria-label={task.title}>
                  <h3
                    style={{
                      ...styles.itemTitle,
                      fontWeight: unread ? 500 : 400,
                    }}
                  >
                    {unread && <span aria-hidden="true">● </span>}
                    {task.title}
                  </h3>
                  <p style={styles.meta}>
                    {unread ? "未读" : (
                      <>
                        已读于 <time dateTime={task.readAt}>{formatTime(task.readAt)}</time>
                      </>
                    )}
                    {" · "}共 {task.versionCount ?? task.versions?.length ?? 0} 个版本
                  </p>
                </article>
                <div style={styles.actions}>
                  <a
                    href={boundURL(`/delivery/${encodeURIComponent(task.id)}`)}
                    style={styles.link}
                    download
                  >
                    下载
                  </a>
                  {unread && (
                    <button
                      type="button"
                      style={styles.button}
                      onClick={() => onRead(task.id)}
                    >
                      标为已读
                    </button>
                  )}
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
