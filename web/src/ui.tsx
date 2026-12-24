import React, { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react';

export type ToastKind = 'success' | 'error' | 'info';

type ToastItem = { id: number; kind: ToastKind; text: string };

type ConfirmOptions = {
  title: string;
  message?: string;
  confirmText?: string;
  cancelText?: string;
  danger?: boolean;
};

type PromptOptions = {
  title: string;
  message?: string;
  label?: string;
  defaultValue?: string;
  placeholder?: string;
  inputType?: 'text' | 'password' | 'number';
  confirmText?: string;
  cancelText?: string;
  minLength?: number;
  validate?: (value: string) => string | null;
};

type UIContextValue = {
  toast: (text: string, kind?: ToastKind) => void;
  confirm: (opts: ConfirmOptions) => Promise<boolean>;
  prompt: (opts: PromptOptions) => Promise<string | null>;
};

const Ctx = createContext<UIContextValue | null>(null);

export function useUI(): UIContextValue {
  const c = useContext(Ctx);
  if (!c) throw new Error('useUI must be used within UIProvider');
  return c;
}

let bridgeToast: ((text: string, kind?: ToastKind) => void) | null = null;

/** 允许非 React 模块（如 api.ts）触发全局提示。 */
export function notify(text: string, kind: ToastKind = 'error') {
  bridgeToast?.(text, kind);
}

function ConfirmDialog({ opts, onClose }: { opts: ConfirmOptions; onClose: (v: boolean) => void }) {
  const btnRef = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    btnRef.current?.focus();
    const h = (e: KeyboardEvent) => { if (e.key === 'Escape') onClose(false); };
    window.addEventListener('keydown', h);
    return () => window.removeEventListener('keydown', h);
  }, [onClose]);
  return (
    <div className="modal-backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose(false); }}>
      <div className="modal" role="alertdialog" aria-modal="true" aria-labelledby="va-confirm-title" aria-describedby={opts.message ? 'va-confirm-desc' : undefined}>
        <h3 id="va-confirm-title" className="modal-title">{opts.title}</h3>
        {opts.message && <p id="va-confirm-desc" className="modal-text">{opts.message}</p>}
        <div className="modal-actions">
          <button type="button" className="btn" onClick={() => onClose(false)}>{opts.cancelText || '取消'}</button>
          <button
            type="button"
            ref={btnRef}
            className={`btn ${opts.danger ? 'btn-danger' : 'btn-primary'}`}
            onClick={() => onClose(true)}
          >
            {opts.confirmText || '确定'}
          </button>
        </div>
      </div>
    </div>
  );
}

function PromptDialog({ opts, onClose }: { opts: PromptOptions; onClose: (v: string | null) => void }) {
  const [value, setValue] = useState(opts.defaultValue || '');
  const [err, setErr] = useState('');
  const inputRef = useRef<HTMLInputElement>(null);
  useEffect(() => {
    inputRef.current?.focus();
    inputRef.current?.select();
    const h = (e: KeyboardEvent) => { if (e.key === 'Escape') onClose(null); };
    window.addEventListener('keydown', h);
    return () => window.removeEventListener('keydown', h);
  }, [onClose]);

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    const v = value.trim();
    if (opts.minLength && v.length < opts.minLength) {
      setErr(`至少需要 ${opts.minLength} 个字符`);
      return;
    }
    if (opts.validate) {
      const m = opts.validate(v);
      if (m) { setErr(m); return; }
    }
    onClose(v);
  };

  return (
    <div className="modal-backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose(null); }}>
      <form className="modal" role="dialog" aria-modal="true" aria-labelledby="va-prompt-title" onSubmit={submit}>
        <h3 id="va-prompt-title" className="modal-title">{opts.title}</h3>
        {opts.message && <p className="modal-text">{opts.message}</p>}
        <label className="modal-field">
          {opts.label || '请输入'}
          <input
            ref={inputRef}
            type={opts.inputType || 'text'}
            value={value}
            onChange={(e) => { setValue(e.target.value); if (err) setErr(''); }}
            placeholder={opts.placeholder}
            autoComplete="off"
          />
        </label>
        {err && <p className="modal-error">{err}</p>}
        <div className="modal-actions">
          <button type="button" className="btn" onClick={() => onClose(null)}>{opts.cancelText || '取消'}</button>
          <button type="submit" className="btn btn-primary">{opts.confirmText || '确定'}</button>
        </div>
      </form>
    </div>
  );
}

const TOAST_TITLE: Record<ToastKind, string> = { success: '成功', error: '出错了', info: '提示' };

export function UIProvider({ children }: { children: React.ReactNode }) {
  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const idRef = useRef(1);

  const dismiss = useCallback((id: number) => setToasts((t) => t.filter((x) => x.id !== id)), []);

  const toast = useCallback((text: string, kind: ToastKind = 'success') => {
    const id = idRef.current++;
    setToasts((t) => [...t.slice(-2), { id, kind, text }]);
    window.setTimeout(() => dismiss(id), kind === 'error' ? 5200 : 3200);
  }, [dismiss]);

  useEffect(() => {
    bridgeToast = toast;
    return () => { bridgeToast = null; };
  }, [toast]);

  const [confirmState, setConfirmState] = useState<(ConfirmOptions & { resolve: (v: boolean) => void }) | null>(null);
  const confirm = useCallback(
    (opts: ConfirmOptions) => new Promise<boolean>((resolve) => setConfirmState({ ...opts, resolve })),
    []
  );
  const closeConfirm = useCallback((v: boolean) => {
    setConfirmState(null);
    confirmState?.resolve(v);
  }, [confirmState]);

  const [promptState, setPromptState] = useState<(PromptOptions & { resolve: (v: string | null) => void }) | null>(null);
  const prompt = useCallback(
    (opts: PromptOptions) => new Promise<string | null>((resolve) => setPromptState({ ...opts, resolve })),
    []
  );
  const closePrompt = useCallback((v: string | null) => {
    setPromptState(null);
    promptState?.resolve(v);
  }, [promptState]);

  return (
    <Ctx.Provider value={{ toast, confirm, prompt }}>
      {children}
      <div className="toast-viewport" aria-live="polite">
        {toasts.map((t) => (
          <div key={t.id} className={`toast toast-${t.kind}`} role={t.kind === 'error' ? 'alert' : 'status'}>
            <span className="toast-dot" aria-hidden="true" />
            <span className="toast-text"><strong>{TOAST_TITLE[t.kind]}：</strong>{t.text}</span>
            <button type="button" className="toast-close" aria-label="关闭提示" onClick={() => dismiss(t.id)}>×</button>
          </div>
        ))}
      </div>
      {confirmState && <ConfirmDialog opts={confirmState} onClose={closeConfirm} />}
      {promptState && <PromptDialog opts={promptState} onClose={closePrompt} />}
    </Ctx.Provider>
  );
}

/** 按钮触发的隐藏文件选择器（避免把 label 装扮成按钮产生的样式错位）。 */
export function FileButton({
  accept,
  onFile,
  children,
  className = 'btn btn-sm',
  disabled,
}: {
  accept: string;
  onFile: (file: File) => void;
  children: React.ReactNode;
  className?: string;
  disabled?: boolean;
}) {
  const ref = useRef<HTMLInputElement>(null);
  return (
    <>
      <button type="button" className={className} disabled={disabled} onClick={() => ref.current?.click()}>
        {children}
      </button>
      <input
        ref={ref}
        type="file"
        accept={accept}
        style={{ display: 'none' }}
        onChange={(e) => {
          const f = e.target.files?.[0];
          if (f) onFile(f);
          e.target.value = '';
        }}
      />
    </>
  );
}
