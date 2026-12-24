import React, { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { useUI } from './ui';

export type Heading = { depth: 2 | 3; text: string; id: string };

type ParseResult = { nodes: React.ReactNode[]; toc: Heading[] };

function stripInline(s: string): string {
  return s.replace(/`([^`]*)`/g, '$1').replace(/\*\*([^*]+)\*\*/g, '$1').replace(/\[([^\]]+)\]\([^)]+\)/g, '$1');
}

export function headingId(text: string, seen: Map<string, number>): string {
  const base = stripInline(text)
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s-]/gu, '')
    .trim()
    .replace(/\s+/g, '-') || 'section';
  const n = (seen.get(base) || 0) + 1;
  seen.set(base, n);
  return n === 1 ? base : `${base}-${n}`;
}

/** 解析受控 Markdown 子集为 React 节点（绝不使用 dangerouslySetInnerHTML）。 */
function renderInline(text: string, prefix: string): React.ReactNode[] {
  const out: React.ReactNode[] = [];
  const re = /(\*\*[^*]+\*\*|`[^`]+`|\[[^\]]+\]\([^)]+\))/g;
  let last = 0;
  let m: RegExpExecArray | null;
  let idx = 0;
  const pushText = (t: string) => {
    if (t) out.push(t);
  };
  while ((m = re.exec(text))) {
    pushText(text.slice(last, m.index));
    const tok = m[0];
    const key = `${prefix}-i${idx++}`;
    if (tok.startsWith('**')) {
      out.push(<strong key={key}>{tok.slice(2, -2)}</strong>);
    } else if (tok.startsWith('`')) {
      out.push(<code key={key}>{tok.slice(1, -1)}</code>);
    } else {
      const mm = /^\[([^\]]+)\]\(([^)]+)\)$/.exec(tok);
      const label = mm ? mm[1] : tok;
      const url = mm ? mm[2].trim() : '#';
      if (url.startsWith('/')) {
        out.push(<Link key={key} to={url}>{label}</Link>);
      } else if (/^https?:\/\//i.test(url)) {
        out.push(<a key={key} href={url} target="_blank" rel="noopener noreferrer">{label}</a>);
      } else {
        out.push(<a key={key} href={url}>{label}</a>);
      }
    }
    last = m.index + tok.length;
  }
  pushText(text.slice(last));
  return out;
}

function splitRow(line: string): string[] {
  let s = line.trim();
  if (s.startsWith('|')) s = s.slice(1);
  if (s.endsWith('|')) s = s.slice(0, -1);
  return s.split('|').map((c) => c.trim());
}

function isTableSep(line: string): boolean {
  return /\|/.test(line) && /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)+\|?\s*$/.test(line);
}

function isBlockStart(lines: string[], i: number): boolean {
  const l = lines[i];
  if (/^\s*(#{1,6})\s+/.test(l)) return true;
  if (/^\s*```/.test(l)) return true;
  if (/^\s*>\s?/.test(l)) return true;
  if (/^\s*([-*+]|\d+[.)])\s+/.test(l)) return true;
  if (/^\s*(---|\*\*\*|___)\s*$/.test(l)) return true;
  if (/\|/.test(l) && i + 1 < lines.length && isTableSep(lines[i + 1])) return true;
  return false;
}

function Codeblock({ lang, code }: { lang: string; code: string }) {
  const { toast } = useUI();
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(code);
      setCopied(true);
      toast('已复制到剪贴板。', 'success');
      window.setTimeout(() => setCopied(false), 1500);
    } catch {
      toast('复制失败，请手动选择代码文本复制。', 'error');
    }
  };
  return (
    <div className="codeblock">
      <div className="codeblock-bar">
        <span className="codeblock-lang">{lang || 'text'}</span>
        <button type="button" className="codeblock-copy" onClick={copy}>{copied ? '已复制' : '复制代码'}</button>
      </div>
      <pre><code>{code}</code></pre>
    </div>
  );
}

function parseMarkdown(source: string, skipFirstH1: boolean): ParseResult {
  const lines = source.replace(/\r\n?/g, '\n').split('\n');
  const nodes: React.ReactNode[] = [];
  const toc: Heading[] = [];
  const seen = new Map<string, number>();
  let i = 0;
  let keyN = 0;
  const nextKey = () => `md-${keyN++}`;

  while (i < lines.length) {
    const line = lines[i];
    if (!line.trim()) { i++; continue; }

    // fenced code block
    const fence = /^\s*```(\S*)\s*$/.exec(line);
    if (fence) {
      const lang = fence[1] || '';
      const buf: string[] = [];
      i++;
      while (i < lines.length && !/^\s*```\s*$/.test(lines[i])) {
        buf.push(lines[i]);
        i++;
      }
      if (i < lines.length) i++; // closing fence
      nodes.push(<Codeblock key={nextKey()} lang={lang} code={buf.join('\n')} />);
      continue;
    }

    // headings
    const heading = /^\s*(#{1,6})\s+(.*?)\s*#*\s*$/.exec(line);
    if (heading) {
      const depth = heading[1].length;
      const text = heading[2];
      i++;
      if (depth === 1 && skipFirstH1) continue;
      const id = headingId(text, seen);
      if (depth === 2 || depth === 3) toc.push({ depth: depth as 2 | 3, text: stripInline(text), id });
      const content = renderInline(text, nextKey());
      if (depth === 1) nodes.push(<h1 key={nextKey()} id={id}>{content}</h1>);
      else if (depth === 2) nodes.push(<h2 key={nextKey()} id={id}>{content}</h2>);
      else if (depth === 3) nodes.push(<h3 key={nextKey()} id={id}>{content}</h3>);
      else nodes.push(<h4 key={nextKey()} id={id}>{content}</h4>);
      continue;
    }

    // horizontal rule
    if (/^\s*(---|\*\*\*|___)\s*$/.test(line)) {
      nodes.push(<hr key={nextKey()} />);
      i++;
      continue;
    }

    // blockquote
    if (/^\s*>\s?/.test(line)) {
      const buf: string[] = [];
      while (i < lines.length && /^\s*>\s?/.test(lines[i])) {
        buf.push(lines[i].replace(/^\s*>\s?/, ''));
        i++;
      }
      const parts = buf.filter((x) => x.trim());
      nodes.push(
        <blockquote key={nextKey()}>
          {parts.map((p, idx) => <p key={idx}>{renderInline(p, nextKey())}</p>)}
        </blockquote>
      );
      continue;
    }

    // table
    if (/\|/.test(line) && i + 1 < lines.length && isTableSep(lines[i + 1])) {
      const headers = splitRow(line);
      i += 2;
      const rows: string[][] = [];
      while (i < lines.length && /\|/.test(lines[i]) && lines[i].trim() !== '') {
        rows.push(splitRow(lines[i]));
        i++;
      }
      nodes.push(
        <div className="table-wrap doc-table" key={nextKey()}>
          <table className="table table-sm">
            <thead><tr>{headers.map((h, hi) => <th key={hi}>{renderInline(h, nextKey())}</th>)}</tr></thead>
            <tbody>
              {rows.map((row, ri) => (
                <tr key={ri}>
                  {headers.map((_, ci) => <td key={ci}>{renderInline(row[ci] || '', nextKey())}</td>)}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      );
      continue;
    }

    // list
    const listMatch = /^\s*([-*+]|\d+[.)])\s+/.exec(line);
    if (listMatch) {
      const ordered = /\d/.test(listMatch[1]);
      const items: React.ReactNode[] = [];
      while (i < lines.length) {
        const m = /^\s*(?:[-*+]|\d+[.)])\s+(.*)$/.exec(lines[i]);
        if (!m) break;
        let text = m[1];
        let checkbox: React.ReactNode = null;
        const cb = /^\[([ xX])\]\s+(.*)$/.exec(text);
        if (cb) {
          checkbox = <input type="checkbox" checked={cb[1].toLowerCase() === 'x'} disabled readOnly />;
          text = cb[2];
        }
        // 续行（缩进且不是新的列表项或块起始）
        i++;
        while (i < lines.length && /^\s{2,}\S/.test(lines[i]) && !/^\s*(?:[-*+]|\d+[.)])\s+/.test(lines[i]) && !isBlockStart(lines, i)) {
          text += ' ' + lines[i].trim();
          i++;
        }
        items.push(
          <li key={nextKey()} className={checkbox ? 'task-item' : undefined}>
            {checkbox}{renderInline(text, nextKey())}
          </li>
        );
      }
      nodes.push(ordered
        ? <ol key={nextKey()}>{items}</ol>
        : <ul key={nextKey()} className="doc-list">{items}</ul>);
      continue;
    }

    // paragraph
    const para: string[] = [];
    while (i < lines.length && lines[i].trim() && !isBlockStart(lines, i)) {
      para.push(lines[i].trim());
      i++;
    }
    if (para.length === 0) { // safety: consume current line to avoid dead loop
      para.push(lines[i].trim());
      i++;
    }
    nodes.push(<p key={nextKey()}>{renderInline(para.join(' '), nextKey())}</p>);
  }
  return { nodes, toc };
}

export default function Markdown({ source, skipFirstH1 = true, withToc = true }: { source: string; skipFirstH1?: boolean; withToc?: boolean }) {
  const parsed = useMemo(() => parseMarkdown(source, skipFirstH1), [source, skipFirstH1]);
  return (
    <div className="doc">
      {withToc && parsed.toc.length > 1 && (
        <details className="doc-toc" open>
          <summary>本页目录</summary>
          <ol>
            {parsed.toc.map((h) => (
              <li key={h.id} className={h.depth === 3 ? 'toc-sub' : undefined}>
                <a href={`#${h.id}`}>{h.text}</a>
              </li>
            ))}
          </ol>
        </details>
      )}
      {parsed.nodes}
    </div>
  );
}
