import { useCallback, useEffect, useState } from 'react';
import { Alert } from '../components/Alert';
import { Badge, StatusBadge } from '../components/Badge';
import { Button } from '../components/Button';
import { Card } from '../components/Card';
import { Confirm } from '../components/Confirm';
import { Empty } from '../components/Empty';
import { Field, Input, Select, SwitchRow } from '../components/Field';
import { Icon } from '../components/Icon';
import { PageHeader } from '../components/PageHeader';
import { Skeleton, Spinner } from '../components/Spinner';
import { api } from '../lib/api';
import type {
  SystemInfo,
  UpdateCheck,
  UpdateHistoryItem,
  UpdateJob,
  UpdateSettings,
} from '../lib/types';
import {
  formatBytes,
  formatDateTime,
  formatNumber,
  formatRelative,
  formatUptime,
  stripV,
} from '../lib/format';
import { RUNTIME_LABELS, UPDATE_MODE_LABELS } from '../lib/labels';
import { useDocumentTitle } from '../lib/hooks';
import { useToast } from '../lib/toast';

type Phase = 'idle' | 'applying' | 'restarting' | 'done' | 'failed';

function sortHistory(items: UpdateHistoryItem[]): UpdateHistoryItem[] {
  return [...items].sort((a, b) => {
    const ta = a.created_at ? new Date(a.created_at).getTime() : 0;
    const tb = b.created_at ? new Date(b.created_at).getTime() : 0;
    return tb - ta;
  });
}

function modeLabel(mode?: string): string {
  return UPDATE_MODE_LABELS[mode || ''] || mode || '未知';
}

function runtimeLabel(runtime?: string): string {
  return RUNTIME_LABELS[runtime || ''] || runtime || '未知';
}

export function SettingsUpdate() {
  const toast = useToast();
  const [info, setInfo] = useState<SystemInfo | null>(null);
  const [history, setHistory] = useState<UpdateHistoryItem[] | null>(null);
  const [settings, setSettings] = useState<UpdateSettings | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);

  const [check, setCheck] = useState<UpdateCheck | null>(null);
  const [checking, setChecking] = useState(false);
  const [checkError, setCheckError] = useState<string | null>(null);

  const [confirmOpen, setConfirmOpen] = useState(false);
  const [startingApply, setStartingApply] = useState(false);
  const [phase, setPhase] = useState<Phase>('idle');
  const [phaseMessage, setPhaseMessage] = useState('');
  const [applyError, setApplyError] = useState<string | null>(null);
  const [activeJobId, setActiveJobId] = useState<number | null>(null);
  const [job, setJob] = useState<UpdateJob | null>(null);
  const [targetVersion, setTargetVersion] = useState('');

  const [repo, setRepo] = useState('');
  const [token, setToken] = useState('');
  const [autoCheck, setAutoCheck] = useState(false);
  const [channel, setChannel] = useState('stable');
  const [repoError, setRepoError] = useState('');
  const [savingRepo, setSavingRepo] = useState(false);
  useDocumentTitle('版本与更新');

  const refreshHistory = useCallback(async () => {
    try {
      const res = await api.system.updateHistory();
      setHistory(sortHistory(res.items || []));
    } catch {
      /* 忽略刷新失败 */
    }
  }, []);

  const refetchInfo = useCallback(async () => {
    try {
      const fresh = await api.system.info();
      setInfo(fresh);
    } catch {
      /* 忽略刷新失败 */
    }
  }, []);

  const loadAll = useCallback(async () => {
    setLoading(true);
    setLoadError(null);
    try {
      const [i, h, s] = await Promise.all([
        api.system.info(),
        api.system.updateHistory(),
        api.settings.getUpdate(),
      ]);
      setInfo(i);
      setHistory(sortHistory(h.items || []));
      setSettings(s);
      setRepo(s.repo || '');
      setAutoCheck(!!s.auto_check);
      setChannel(s.channel || 'stable');
      setToken('');
    } catch (err) {
      setLoadError(err instanceof Error ? err.message : '运行信息加载失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const handleCheck = async () => {
    setChecking(true);
    setCheckError(null);
    setApplyError(null);
    try {
      const res = await api.system.updateCheck();
      setCheck(res);
      if (res.error) {
        setCheckError(res.error);
      } else if (res.has_update) {
        toast.info(`发现新版本 ${res.latest_version}`);
      } else {
        toast.success('当前已是最新版本');
      }
    } catch (err) {
      setCheck(null);
      const message = err instanceof Error ? err.message : '检查更新失败，请稍后重试';
      setCheckError(message);
      toast.error(message);
    } finally {
      setChecking(false);
    }
  };

  const handleApply = async () => {
    if (!check || !check.latest_version) return;
    setConfirmOpen(false);
    setStartingApply(true);
    setApplyError(null);
    setJob(null);
    try {
      const res = await api.system.updateApply(check.latest_version);
      setTargetVersion(check.latest_version);
      setPhase('applying');
      setPhaseMessage('更新任务已创建，正在准备…');
      setJob({
        id: res.job_id,
        type: 'update',
        status: 'pending',
        progress: 0,
        message: '更新任务已创建',
        created_at: new Date().toISOString(),
        finished_at: null,
        from_version: check.current_version,
        to_version: check.latest_version,
        mode: res.mode,
      });
      setActiveJobId(res.job_id);
    } catch (err) {
      const message = err instanceof Error ? err.message : '启动更新失败，请稍后重试';
      setApplyError(message);
      toast.error(message);
    } finally {
      setStartingApply(false);
    }
  };

  useEffect(() => {
    if (activeJobId === null) return;
    let cancelled = false;
    let timer: number | undefined;
    const target = stripV(targetVersion);

    const finishSuccess = async (ver: string, message?: string) => {
      if (cancelled) return;
      setPhase('done');
      setPhaseMessage(message || `已更新到 ${ver}`);
      setActiveJobId(null);
      toast.success(`更新完成，当前版本 ${ver}`);
      setCheck((prev) => (prev ? { ...prev, current_version: ver, has_update: false } : prev));
      await refetchInfo();
      await refreshHistory();
    };

    const beginRestartWatch = () => {
      if (cancelled) return;
      setPhase('restarting');
      setPhaseMessage('服务正在重启，等待服务恢复…');
      const startedAt = Date.now();
      const watch = async () => {
        if (cancelled) return;
        if (Date.now() - startedAt > 120000) {
          setPhase('failed');
          setApplyError('等待服务恢复超时（120 秒）。服务可能仍在重启，请稍后手动刷新本页确认版本。');
          setActiveJobId(null);
          return;
        }
        try {
          const st = await api.system.status();
          if (cancelled) return;
          if (stripV(st.version) === target) {
            await finishSuccess(st.version, `服务已重启，当前版本 ${st.version}`);
            return;
          }
        } catch {
          /* 服务尚未恢复，继续等待 */
        }
        timer = window.setTimeout(watch, 2000);
      };
      timer = window.setTimeout(watch, 1500);
    };

    const pollJob = async () => {
      if (cancelled) return;
      try {
        const res = await api.system.updateJob(activeJobId);
        if (cancelled) return;
        setJob(res);
        setPhaseMessage(res.message || '正在执行更新…');
        if (res.status === 'done') {
          try {
            const st = await api.system.status();
            if (cancelled) return;
            if (stripV(st.version) === target) {
              await finishSuccess(st.version, res.message || '更新完成');
              return;
            }
          } catch {
            /* 继续进入重启等待 */
          }
          beginRestartWatch();
          return;
        }
        if (res.status === 'failed') {
          setPhase('failed');
          setApplyError(res.message || '更新失败，请查看更新历史或服务日志。');
          setActiveJobId(null);
          void refreshHistory();
          void refetchInfo();
          return;
        }
      } catch {
        if (cancelled) return;
        beginRestartWatch();
        return;
      }
      timer = window.setTimeout(pollJob, 1500);
    };

    timer = window.setTimeout(pollJob, 500);
    return () => {
      cancelled = true;
      if (timer) window.clearTimeout(timer);
    };
  }, [activeJobId, targetVersion, toast, refetchInfo, refreshHistory]);

  const repoDirty =
    !!settings &&
    (repo.trim() !== (settings.repo || '') ||
      autoCheck !== !!settings.auto_check ||
      channel !== (settings.channel || 'stable') ||
      token !== '');

  const handleSaveRepo = async () => {
    const value = repo.trim();
    if (!/^[\w.-]+\/[\w.-]+$/.test(value)) {
      setRepoError('请输入 owner/repo 格式，例如 Mr-losfer/polaris-geo');
      return;
    }
    setSavingRepo(true);
    setRepoError('');
    try {
      await api.settings.putUpdate({ repo: value, token, auto_check: autoCheck, channel });
      toast.success('更新仓库配置已保存');
      try {
        const fresh = await api.settings.getUpdate();
        setSettings(fresh);
        setRepo(fresh.repo || '');
        setAutoCheck(!!fresh.auto_check);
        setChannel(fresh.channel || 'stable');
        setToken('');
      } catch {
        setToken('');
      }
    } catch (err) {
      const message = err instanceof Error ? err.message : '保存失败，请重试';
      setRepoError(message);
      toast.error(message);
    } finally {
      setSavingRepo(false);
    }
  };

  const dismissProgress = () => {
    setPhase('idle');
    setPhaseMessage('');
    setApplyError(null);
    setJob(null);
    setTargetVersion('');
  };

  if (loading) {
    return (
      <div>
        <PageHeader title="版本与更新" description="查看当前运行状态，连接 GitHub Release 实现版本检测、变更记录与一键更新。" />
        <div className="card settings-skel">
          <Skeleton width={120} height={14} />
          <div className="update-skel-grid">
            {[0, 1, 2, 3, 4, 5, 6, 7].map((i) => (
              <div className="settings-skel-field" key={i}>
                <Skeleton width={64} height={11} />
                <Skeleton width="70%" height={18} />
              </div>
            ))}
          </div>
        </div>
      </div>
    );
  }

  if (loadError && !info) {
    return (
      <div>
        <PageHeader title="版本与更新" description="查看当前运行状态，连接 GitHub Release 实现版本检测、变更记录与一键更新。" />
        <div className="card">
          <Empty
            title="运行信息加载失败"
            description={loadError}
            action={
              <Button variant="primary" icon={<Icon name="refresh" size={16} />} onClick={() => void loadAll()}>
                重新加载
              </Button>
            }
          />
        </div>
      </div>
    );
  }

  const repoName = settings?.repo || repo || 'Mr-losfer/polaris-geo';

  return (
    <div>
      <PageHeader title="版本与更新" description="查看当前运行状态，连接 GitHub Release 实现版本检测、变更记录与一键更新。" />

      <Card
        title="运行信息"
        subtitle="当前实例的版本、环境与内容概况"
        className="update-info-card"
        action={
          <Button variant="secondary" icon={<Icon name="refresh" size={15} />} loading={checking} onClick={() => void handleCheck()}>
            检查更新
          </Button>
        }
      >
        {info ? (
          <>
            <div className="info-grid">
              <div className="info-cell">
                <span className="info-cell-label">当前版本</span>
                <span className="info-cell-value mono">{info.version || 'dev'}</span>
              </div>
              <div className="info-cell">
                <span className="info-cell-label">Commit</span>
                <span className="info-cell-value mono">{info.commit ? info.commit.slice(0, 7) : '—'}</span>
              </div>
              <div className="info-cell">
                <span className="info-cell-label">构建时间</span>
                <span className="info-cell-value">{info.build_time ? formatDateTime(info.build_time) : '—'}</span>
              </div>
              <div className="info-cell">
                <span className="info-cell-label">Go 版本</span>
                <span className="info-cell-value mono">{info.go_version || '—'}</span>
              </div>
              <div className="info-cell">
                <span className="info-cell-label">运行环境</span>
                <span className="info-cell-value">{runtimeLabel(info.runtime)}</span>
              </div>
              <div className="info-cell">
                <span className="info-cell-label">更新模式</span>
                <span className="info-cell-value">
                  {modeLabel(info.update_mode)}
                  <span className="info-cell-sub">{info.can_self_update ? '支持一键更新' : '仅支持手动更新'}</span>
                </span>
              </div>
              <div className="info-cell">
                <span className="info-cell-label">运行时长</span>
                <span className="info-cell-value">{formatUptime(info.uptime_seconds)}</span>
              </div>
              <div className="info-cell">
                <span className="info-cell-label">数据库大小</span>
                <span className="info-cell-value num">{formatBytes(info.db_size_bytes)}</span>
              </div>
            </div>
            <div className="count-row">
              <div className="count-item">
                <span>文章</span>
                <strong className="num">{formatNumber(info.counts?.articles)}</strong>
              </div>
              <div className="count-item">
                <span>关键词</span>
                <strong className="num">{formatNumber(info.counts?.keywords)}</strong>
              </div>
              <div className="count-item">
                <span>链接</span>
                <strong className="num">{formatNumber(info.counts?.links)}</strong>
              </div>
              <div className="count-item">
                <span>访问记录</span>
                <strong className="num">{formatNumber(info.counts?.visits)}</strong>
              </div>
            </div>
          </>
        ) : (
          <Empty compact title="暂无运行信息" description="请稍后重试或刷新页面。" />
        )}
      </Card>

      <Card title="版本检测" subtitle="对比当前版本与 GitHub 最新 Release" className="update-check-card">
        {checking && !check ? (
          <div className="check-loading">
            <Spinner size={18} />
            <span>正在向 GitHub 获取最新版本信息…</span>
          </div>
        ) : checkError && !check ? (
          <Alert
            kind="danger"
            title="检查更新失败"
            actions={
              <Button size="sm" variant="secondary" onClick={() => void handleCheck()}>
                重试
              </Button>
            }
          >
            {checkError}
          </Alert>
        ) : !check ? (
          <Empty
            compact
            title="尚未检查更新"
            description="点击「检查更新」，从 GitHub Releases 获取最新版本与更新日志。"
            action={
              <Button variant="secondary" icon={<Icon name="refresh" size={15} />} loading={checking} onClick={() => void handleCheck()}>
                检查更新
              </Button>
            }
          />
        ) : (
          <div className="check-result">
            <div className="update-compare">
              <div className="version-box">
                <span className="version-label">当前版本</span>
                <span className="version-num mono">{check.current_version || info?.version || 'dev'}</span>
              </div>
              <span className="version-arrow">
                <Icon name="chevron" size={18} className="chev-right" />
              </span>
              <div className="version-box">
                <span className="version-label">最新版本</span>
                <span className="version-num mono">{check.latest_version || '—'}</span>
              </div>
              <div className="version-status">
                {check.error && !check.latest_version ? (
                  <Badge tone="warn">检测受限</Badge>
                ) : check.has_update ? (
                  <Badge tone="info">有新版本可用</Badge>
                ) : (
                  <Badge tone="ok">已是最新</Badge>
                )}
              </div>
            </div>

            {check.error && (
              <Alert kind="warn" title="检测提示" className="update-check-alert">
                {check.error}
              </Alert>
            )}

            <div className="check-meta">
              {check.published_at && <span>发布时间：{formatDateTime(check.published_at)}</span>}
              {check.checked_at && <span>检测时间：{formatRelative(check.checked_at)}</span>}
              <span>更新模式：{modeLabel(check.update_mode || info?.update_mode)}</span>
            </div>

            {check.release_notes && (
              <div className="release-notes">
                <div className="release-notes-title">更新日志</div>
                <pre className="release-notes-body">{check.release_notes}</pre>
              </div>
            )}

            <div className="check-actions">
              {check.release_url && (
                <a className="btn btn--secondary" href={check.release_url} target="_blank" rel="noreferrer">
                  <Icon name="external" size={15} />
                  查看 Release
                </a>
              )}
              {check.has_update &&
                (check.can_auto_update ? (
                  <Button
                    variant="primary"
                    icon={<Icon name="download" size={16} />}
                    loading={startingApply}
                    disabled={phase === 'applying' || phase === 'restarting'}
                    onClick={() => setConfirmOpen(true)}
                  >
                    一键更新到 {check.latest_version}
                  </Button>
                ) : (
                  <span className="check-hint">当前环境不支持自动更新，请参考下方手动更新指引。</span>
                ))}
            </div>
          </div>
        )}

        {phase === 'idle' && applyError && (
          <Alert kind="danger" title="无法启动更新" className="update-progress-alert">
            {applyError}
          </Alert>
        )}

        {phase !== 'idle' && (
          <div className={`update-progress update-progress--${phase}`}>
            <div className="update-progress-head">
              <span className="update-progress-icon">
                {(phase === 'applying' || phase === 'restarting') && <Spinner size={18} />}
                {phase === 'done' && <Icon name="check" size={18} />}
                {phase === 'failed' && <Icon name="alert" size={18} />}
              </span>
              <div className="update-progress-text">
                <div className="update-progress-title">
                  {phase === 'applying' && `正在更新到 ${targetVersion}`}
                  {phase === 'restarting' && '服务正在重启…'}
                  {phase === 'done' && '更新已完成'}
                  {phase === 'failed' && '更新失败'}
                </div>
                <div className="update-progress-msg">
                  {phase === 'failed'
                    ? applyError || phaseMessage || '更新失败'
                    : phaseMessage || (phase === 'restarting' ? '正在等待服务重新上线…' : '')}
                </div>
              </div>
              {(phase === 'done' || phase === 'failed') && (
                <Button size="sm" variant="ghost" onClick={dismissProgress}>
                  关闭
                </Button>
              )}
            </div>
            {phase === 'applying' && (
              <>
                <div className="progress">
                  <div
                    className="progress-bar"
                    style={{ width: `${Math.min(100, Math.max(4, job?.progress ?? 0))}%` }}
                  />
                </div>
                <div className="update-progress-note">
                  正在执行更新任务 #{job?.id ?? activeJobId}，请勿手动停止服务。
                </div>
              </>
            )}
            {phase === 'restarting' && (
              <>
                <div className="progress progress--indeterminate">
                  <div className="progress-bar" />
                </div>
                <div className="update-progress-note">
                  更新过程中服务会短暂中断，页面会自动检测服务恢复并确认版本，最长等待 120 秒。
                </div>
              </>
            )}
            {phase === 'done' && (
              <div className="progress">
                <div className="progress-bar" style={{ width: '100%' }} />
              </div>
            )}
          </div>
        )}
      </Card>

      <Card title="更新历史" subtitle="记录每次在线更新的版本、模式与结果" table className="update-history-card">
        {history && history.length > 0 ? (
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>时间</th>
                  <th>版本变化</th>
                  <th>模式</th>
                  <th>状态</th>
                  <th>消息</th>
                </tr>
              </thead>
              <tbody>
                {history.map((item) => (
                  <tr key={item.id}>
                    <td className="td-time">{formatDateTime(item.created_at)}</td>
                    <td>
                      <span className="history-version mono">{item.from_version || '—'}</span>
                      <Icon name="chevron" size={13} className="chev-right history-arrow" />
                      <span className="history-version mono">{item.to_version || '—'}</span>
                    </td>
                    <td>{modeLabel(item.mode)}</td>
                    <td>
                      <StatusBadge kind="update" value={item.status} />
                    </td>
                    <td>
                      <span className="history-msg" title={item.message || ''}>
                        {item.message || '—'}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : history === null ? (
          <div className="card-body">
            <Skeleton height={72} radius={8} />
          </div>
        ) : (
          <div className="card-body">
            <Empty compact title="暂无更新记录" description="执行一次在线更新后，这里会记录版本变化与结果。" />
          </div>
        )}
      </Card>

      <Card title="GitHub 仓库与检查策略" subtitle="用于检测 Release 新版本；私有仓库或遇到 API 限流时可填写 Token">
        <div className="stack-form">
          {repoError && <Alert kind="danger">{repoError}</Alert>}
          <div className="field-row">
            <Field label="GitHub 仓库" htmlFor="update-repo" hint="格式为 owner/repo，默认 Mr-losfer/polaris-geo。">
              <Input
                id="update-repo"
                value={repo}
                onChange={(e) => {
                  setRepo(e.target.value);
                  if (repoError) setRepoError('');
                }}
                placeholder="owner/repo"
                autoComplete="off"
              />
            </Field>
            <Field
              label="GitHub Token（可选）"
              htmlFor="update-token"
              hint="留空保存时不会修改已保存的 Token；仅用于读取 Release 信息。"
            >
              <Input
                id="update-token"
                type="password"
                value={token}
                onChange={(e) => setToken(e.target.value)}
                placeholder={settings?.has_token ? `已保存：${settings.token}` : 'ghp_…（可选）'}
                autoComplete="new-password"
              />
            </Field>
          </div>
          <div className="field-row">
            <div className="form-switch-box">
              <SwitchRow
                title="开启自动检查"
                desc="后台会定期请求 GitHub Releases，发现新版本后在控制台提示。"
                checked={autoCheck}
                onChange={setAutoCheck}
              />
            </div>
            <Field label="更新通道" htmlFor="update-channel" hint="当前仅支持 stable 稳定版通道，仅跟踪正式 Release。">
              <Select id="update-channel" value={channel} onChange={(e) => setChannel(e.target.value)}>
                <option value="stable">stable · 稳定版</option>
              </Select>
            </Field>
          </div>
          <div className="form-footer">
            <span className="form-footer-note">{repoDirty ? '有未保存的修改' : '配置已是最新'}</span>
            <Button
              variant="primary"
              loading={savingRepo}
              disabled={!repoDirty || savingRepo}
              onClick={() => void handleSaveRepo()}
            >
              保存仓库配置
            </Button>
          </div>
        </div>
      </Card>

      <Card className="manual-card">
        <details>
          <summary className="manual-summary">
            <span>
              <span className="card-title">手动更新指引</span>
              <span className="card-sub">自动更新不可用，或希望手动控制更新过程时使用</span>
            </span>
            <Icon name="chevron" size={16} className="details-chevron" />
          </summary>
          <div className="manual-body">
            <div className="manual-block">
              <div className="manual-title">Docker Compose 部署</div>
              <pre className="code-block">{`docker compose pull && docker compose up -d`}</pre>
              <p className="manual-note">拉取最新镜像并重建容器；数据卷中的数据库与设置会被保留。</p>
            </div>
            <div className="manual-block">
              <div className="manual-title">二进制部署</div>
              <pre className="code-block">{`curl -fsSL https://github.com/${repoName}/releases/latest/download/polaris_<version>_linux_amd64.tar.gz -o polaris.tar.gz
tar -xzf polaris.tar.gz polaris
chmod +x polaris
mv polaris /app/polaris && sudo systemctl restart polaris`}</pre>
              <p className="manual-note">请将 &lt;version&gt; 替换为实际版本号，并按运行架构（amd64 / arm64）与部署方式调整路径与重启命令。</p>
            </div>
          </div>
        </details>
      </Card>

      <Confirm
        open={confirmOpen}
        title={`确认更新到 ${check?.latest_version || ''}？`}
        confirmText="开始更新"
        onCancel={() => {
          if (!startingApply) setConfirmOpen(false);
        }}
        onConfirm={() => void handleApply()}
        message={
          <>
            更新期间服务会短暂中断：Docker 部署会自动重建并重启容器，二进制部署会替换程序并重启进程。已发布内容、设置与数据均会保留，更新完成后页面会自动确认新版本。
          </>
        }
      />
    </div>
  );
}
