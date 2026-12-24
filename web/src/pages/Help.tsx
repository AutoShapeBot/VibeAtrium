import React, { useEffect, useState } from 'react';
import { Link, useLocation, useParams } from 'react-router-dom';
import { api, downloadFile } from '../api';
import { IconBook } from '../icons';
import Markdown from '../markdown';
import { useUI } from '../ui';

const AUDIENCE_LABEL: Record<string, string> = {
  user: '全体用户',
  auditor: '审计员',
  platform_admin: '平台管理员',
};

type ManualMeta = {
  slug: string; title: string; summary: string; audience: string[];
  order: number; tags: string[]; updated: string; url: string;
};

type ManualDetail = ManualMeta & { markdown: string; rawUrl: string };

function audienceText(list: string[]): string {
  return list.map((r) => AUDIENCE_LABEL[r] || r).join(' / ');
}

export default function Help() {
  const { slug } = useParams();
  const loc = useLocation();
  const { toast } = useUI();
  const [items, setItems] = useState<ManualMeta[]>([]);
  const [article, setArticle] = useState<ManualDetail | null>(null);
  const [listLoading, setListLoading] = useState(true);
  const [articleLoading, setArticleLoading] = useState(false);
  const [err, setErr] = useState('');
  const [aErr, setAErr] = useState('');

  useEffect(() => {
    api('/manuals')
      .then((r) => setItems(r.items || []))
      .catch((e) => setErr(e.message))
      .finally(() => setListLoading(false));
  }, []);

  useEffect(() => {
    if (!slug) { setArticle(null); setAErr(''); return; }
    setArticleLoading(true); setAErr(''); setArticle(null);
    api(`/manuals/${encodeURIComponent(slug)}`)
      .then((r) => setArticle(r))
      .catch((e) => setAErr(e.message))
      .finally(() => setArticleLoading(false));
  }, [slug]);

  useEffect(() => {
    if (!article) return;
    const id = decodeURIComponent(loc.hash.replace(/^#/, ''));
    if (!id) return;
    const t = window.setTimeout(() => {
      document.getElementById(id)?.scrollIntoView({ block: 'start' });
    }, 60);
    return () => window.clearTimeout(t);
  }, [article, loc.hash, slug]);

  const copyMarkdown = async () => {
    if (!article) return;
    try {
      await navigator.clipboard.writeText(article.markdown);
      toast('已复制本文 Markdown，可粘贴给大模型或存入笔记。', 'success');
    } catch {
      toast('复制失败，请使用页面选择文本复制。', 'error');
    }
  };

  if (!slug) {
    const integration = items.find((m) => m.slug === 'integration-guide');
    return (
      <div>
        <div className="page-head">
          <div>
            <h1>使用手册</h1>
            <p className="muted">按当前账号角色显示可读指南：普通用户看门户与申请流程，应用负责人看接入与变更，管理员看审核与组织维护，审计员看只读审计说明。</p>
          </div>
          <div className="detail-actions">
            {integration && <Link className="btn btn-primary" to={`/help/${integration.slug}`}>应用接入与开发指引</Link>}
            <button type="button" className="btn" onClick={() => downloadFile('/openapi.yaml')}>下载 OpenAPI 规范</button>
          </div>
        </div>
        <div className="alert alert-info">
          手册内容随平台离线内置，不依赖公网；支持通过接口读取（<span className="mono">GET /api/v1/manuals</span>，加 <span className="mono">?format=markdown</span> 获取原始 Markdown），便于大模型与自动化脚本直接检索。
        </div>
        {err && <div className="alert alert-error">{err}</div>}
        {listLoading ? <div className="loading">加载中…</div> : (
          <div className="doc-cards">
            {items.map((m) => (
              <article className="card doc-card" key={m.slug}>
                <div className="doc-card-head">
                  <span className="doc-card-icon"><IconBook size={20} /></span>
                  <div>
                    <h2><Link to={`/help/${m.slug}`}>{m.title}</Link></h2>
                    <div className="doc-meta">
                      <span className="chip chip-blue">适用：{audienceText(m.audience)}</span>
                      {m.tags.map((t) => <span className="chip" key={t}>{t}</span>)}
                    </div>
                  </div>
                </div>
                <p className="muted doc-card-summary">{m.summary}</p>
                <div className="doc-card-foot">
                  <span className="muted small">更新于 {m.updated}</span>
                  <Link className="btn btn-sm" to={`/help/${m.slug}`}>开始阅读</Link>
                </div>
              </article>
            ))}
            {items.length === 0 && <div className="empty-state"><h3>暂无可读手册</h3></div>}
          </div>
        )}
      </div>
    );
  }

  return (
    <div>
      <div className="docs-layout">
        <aside className="card doc-nav">
          <div className="doc-nav-title"><IconBook size={16} /> 使用手册</div>
          <Link className="doc-nav-all" to="/help">← 全部手册</Link>
          <nav aria-label="手册目录">
            {items.map((m) => (
              <Link key={m.slug} to={`/help/${m.slug}`} className={`doc-nav-link${m.slug === slug ? ' active' : ''}`}>
                {m.title}
              </Link>
            ))}
          </nav>
          <div className="doc-nav-foot">
            <button type="button" className="btn btn-sm btn-block" onClick={() => downloadFile('/openapi.yaml')}>下载 OpenAPI 规范</button>
            <p className="hint">接口文档随平台内置；手册也可经 <span className="mono">/api/v1/manuals</span> 供 Agent 读取。</p>
          </div>
        </aside>

        <div className="doc-main">
          {aErr && (
            <div className="empty-state">
              <h3>无法查看该手册</h3>
              <p>{aErr}</p>
              <Link className="btn" to="/help">返回手册列表</Link>
            </div>
          )}
          {!aErr && articleLoading && <div className="loading">加载中…</div>}
          {!aErr && article && (
            <article className="card doc-article">
              <header className="doc-head">
                <div>
                  <h1>{article.title}</h1>
                  <div className="doc-meta">
                    <span className="chip chip-blue">适用：{audienceText(article.audience)}</span>
                    {article.tags.map((t) => <span className="chip" key={t}>{t}</span>)}
                    <span className="muted small">更新于 {article.updated}</span>
                  </div>
                </div>
                <div className="detail-actions">
                  <button type="button" className="btn btn-sm" onClick={copyMarkdown}>复制 Markdown</button>
                </div>
              </header>
              <Markdown source={article.markdown} skipFirstH1 />
            </article>
          )}
        </div>
      </div>
    </div>
  );
}
