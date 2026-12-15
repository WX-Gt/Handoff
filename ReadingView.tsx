import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";

export type Evidence = { id: string; name?: string; body: string };

export function ReadingView({ text }: { text: string }) {
  return (
    <div className="md-reading">
      <Markdown remarkPlugins={[remarkGfm]} skipHtml components={{
        table: ({children}) => <div className="md-table" tabIndex={0}><table>{children}</table></div>,
        img: ({alt}) => <span>{alt}</span>
      }}>{text}</Markdown>
    </div>
  );
}

export function Sources({ items }: { items: Evidence[] }) {
  if (!items.length) return <p>无相关资料</p>;
  return <ul className="source-list">{items.map(item =>
    <li key={item.id}>
      <div className="source-heading">{item.name && <strong>{item.name}</strong>}{item.name&&item.id.length>24?<details className="ref-id"><summary>资料编号</summary><code>{item.id}</code></details>:<code>{item.id}</code>}</div>
      <ReadingView text={item.body}/>
    </li>
  )}</ul>;
}
