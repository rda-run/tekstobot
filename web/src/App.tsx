import { useEffect, useRef, useState } from "react";
import { Badge, Button, Checkbox, Dialog, Loader, Select } from "@cloudflare/kumo";
import {
  CheckIcon,
  MoonIcon,
  SignInIcon,
  SunIcon,
  TrashIcon,
  UsersIcon,
  WarningIcon,
  XIcon,
} from "@phosphor-icons/react";
import { api, whenUnauthorized, type Info, type Media, type Phone, type Status } from "./api";
import { showError } from "./avisos";
import { useTheme } from "./preferencias";

const ALL = "all"; // valor do filtro para todos os usuários

function when(iso: string) {
  return new Date(iso).toLocaleString("pt-BR", {
    day: "2-digit", month: "2-digit", year: "numeric",
    hour: "2-digit", minute: "2-digit", hourCycle: "h23",
  });
}

export function App() {
  const [info, setInfo] = useState<Info | null>(null);
  const [status, setStatus] = useState<Status | null>(null);
  const [media, setMedia] = useState<Media[] | null>(null);
  const [filter, setFilter] = useState(ALL);
  const [checked, setChecked] = useState<ReadonlySet<number>>(new Set());
  const [access, setAccess] = useState(false);
  const [signedOut, setSignedOut] = useState(false);

  // O histórico é grande para baixar a cada consulta: só quando a revisão muda.
  const revision = useRef("");
  const load = async () => {
    const s = await api.status();
    setStatus(s);
    if (s.mediaRevision !== revision.current) {
      setMedia(await api.media());
      revision.current = s.mediaRevision;
    }
  };

  useEffect(() => {
    whenUnauthorized(() => setSignedOut(true));
    api.info().then(setInfo, showError);
  }, []);

  const ready = info !== null && !info.migrationError && !signedOut;
  useEffect(() => {
    if (!ready) return;
    load().catch(showError);
    // Falhas aqui ficam caladas: um aviso de erro a cada 5s não ajudaria ninguém.
    const id = setInterval(() => load().catch(() => {}), 5000);
    return () => clearInterval(id);
  }, [ready]);

  // Com info já carregado, o 401 veio no meio do uso: a sessão expirou.
  if (signedOut) return <Login expired={info !== null} />;
  if (!info) {
    return (
      <div className="flex min-h-screen items-center justify-center">
        <Loader size={24} aria-label="Carregando" />
      </div>
    );
  }
  if (info.migrationError) return <Maintenance info={info} />;

  const senders = new Map(media?.map((m) => [m.senderPhone, m.senderName || m.senderPhone]));
  const filterItems = Object.fromEntries([[ALL, "Todos os usuários"], ...[...senders].sort((a, b) => a[1].localeCompare(b[1]))]);
  const shown = media?.filter((m) => filter === ALL || m.senderPhone === filter);
  // Só conta o que está à vista: trocar o filtro não pode apagar registros escondidos.
  const selected = shown?.filter((m) => checked.has(m.id)).map((m) => m.id) ?? [];
  const allSelected = selected.length > 0 && selected.length === shown?.length;
  const deleteMedia = (ids: number[]) => api.deleteMedia(ids).then(load).catch(showError);

  return (
    <div className="flex min-h-screen flex-col">
      <Header info={info} status={status} onAccess={() => setAccess(true)} />
      <main className="mx-auto w-full max-w-[1200px] flex-1 px-4 pt-8 pb-16 sm:px-8">
        <section aria-labelledby="t-history" className="overflow-hidden rounded-md border border-kumo-hairline bg-kumo-base">
          <div className="flex min-h-14 flex-wrap items-center gap-3 border-b border-kumo-tint py-2 pr-3 pl-5">
            {shown && shown.length > 0 && (
              <Checkbox
                aria-label="Selecionar todos os registros"
                checked={allSelected}
                indeterminate={selected.length > 0 && !allSelected}
                onCheckedChange={() => setChecked(new Set(allSelected ? [] : shown.map((m) => m.id)))}
              />
            )}
            <h1 id="t-history" className="rotulo !text-xs">Histórico de transcrições</h1>
            {selected.length > 0 && (
              <div className="flex items-center gap-1 font-mono text-xs text-kumo-subtle">
                Selecionados: {selected.length}
                <DeleteButton label="Apagar para sempre os registros selecionados" onDelete={() => deleteMedia(selected)} />
              </div>
            )}
            <div className="ml-auto w-full sm:w-[220px]">
              <Select aria-label="Filtrar por usuário" className="w-full" value={filter} onValueChange={(v) => setFilter(v ?? ALL)} items={filterItems} />
            </div>
          </div>
          {!shown ? (
            <div className="flex justify-center py-12">
              <Loader size={24} aria-label="Carregando" />
            </div>
          ) : shown.length === 0 ? (
            <div className="px-5 py-12 text-center">
              <p className="m-0 font-mono text-sm font-bold text-[var(--teksto-ink)]">Nenhum áudio</p>
              <p className="m-0 mt-1 text-sm text-kumo-subtle">Cada áudio que o bot recebe aparece aqui.</p>
            </div>
          ) : (
            <ul className="m-0 list-none p-0">
              {shown.map((m) => (
                <MediaRow
                  key={m.id}
                  media={m}
                  checked={checked.has(m.id)}
                  onCheck={(on) => setChecked(new Set(on ? [...checked, m.id] : [...checked].filter((id) => id !== m.id)))}
                  onDelete={() => deleteMedia([m.id])}
                />
              ))}
            </ul>
          )}
        </section>
      </main>
      {access && status && <AccessDialog status={status} onClose={() => setAccess(false)} onChange={() => load().catch(showError)} />}
      {status && !status.connected && <PairingDialog qr={status.qr} onReset={load} />}
    </div>
  );
}

// Tela de login no desenho do Fractessa: dividida pela proporção áurea (1 : 1,618),
// com o painel da marca na parte menor e o conteúdo no ponto áureo da vertical.
function Login({ expired }: { expired: boolean }) {
  return (
    <div className="min-h-dvh lg:grid lg:grid-cols-[1fr_1.618fr]">
      <div className="login-panel hidden flex-col justify-between p-12 lg:flex">
        <div className="flex items-center gap-2.5 self-start rounded-md bg-[#0b0f13] py-2 pr-4 pl-2">
          <Mark size={36} />
          <span className="font-brand text-xl font-bold tracking-tight text-[#eef3f6]">
            tekstobot<span className="text-[#5e87ca]">_</span>
          </span>
          <span className="font-mono text-sm text-[#55636f]">/ rda.run</span>
        </div>
        <p className="m-0 max-w-sm self-start rounded-md bg-[#0b0f13] px-5 pt-4 pb-5 font-mono text-3xl leading-tight font-bold tracking-tight text-[#eef3f6]">
          O áudio entra, <span className="text-[#93bee5]">o texto sai.</span>
        </p>
      </div>
      <main className="grid min-h-dvh grid-rows-[1fr_auto_1.618fr] justify-items-center px-6 py-10">
        <div className="row-start-2 flex w-full max-w-sm flex-col items-start gap-7">
          <Mark size={72} />
          <div className="flex flex-col gap-2">
            <h1 className="m-0 font-mono text-2xl font-bold tracking-tight text-[var(--teksto-ink)]">Entre no TekstoBot</h1>
            <p className="m-0 text-sm text-kumo-subtle">
              {expired ? "A sua sessão expirou. Entre de novo para continuar." : "Use a sua conta de login único para abrir o painel."}
            </p>
          </div>
          <Button variant="primary" size="lg" icon={SignInIcon} onClick={() => location.assign("/auth/login")}>
            Entrar
          </Button>
        </div>
      </main>
    </div>
  );
}

// Logo do TekstoBot (web/public/logo.svg, o mesmo do site tekstobot.rda.run).
function Mark({ size }: { size: number }) {
  return <img src="/logo.svg" alt="" width={size} height={size} className="shrink-0" />;
}

function Header({ info, status, onAccess }: { info: Info; status: Status | null; onAccess: () => void }) {
  const [theme, toggleTheme] = useTheme();
  const pending = status?.attempts.length ?? 0;
  const themeLabel = theme === "dark" ? "Usar tema claro" : "Usar tema escuro";
  return (
    <header className="sticky top-0 z-10 border-b border-kumo-hairline bg-kumo-canvas/90 backdrop-blur">
      <div className="mx-auto flex min-h-14 w-full max-w-[1200px] flex-wrap items-center gap-x-6 gap-y-1 px-4 py-1.5 sm:px-8">
        <a href="/" className="flex items-center gap-2.5 no-underline">
          <Mark size={34} />
          <span className="font-brand text-[17px] font-bold tracking-tight text-[var(--teksto-ink)]">
            tekstobot<span className="text-kumo-brand">_</span>
          </span>
          <span className="font-mono text-[13px] text-kumo-inactive">/ rda.run</span>
        </a>
        {status && (
          <span className="flex items-center gap-2 font-mono text-xs text-kumo-subtle">
            <span className={"inline-block size-2 rounded-full " + (status.connected ? "bg-kumo-success" : "bg-kumo-danger")} />
            {status.connected ? "conectado" : "desconectado"}
          </span>
        )}
        <div className="ml-auto flex items-center gap-2">
          <span className="mr-1 hidden font-mono text-xs text-kumo-inactive sm:inline">v{info.version}</span>
          <Button size="sm" variant="outline" icon={UsersIcon} onClick={onAccess}>
            Acessos
            {pending > 0 && <Badge variant="error">{pending}</Badge>}
          </Button>
          <Button size="sm" shape="square" variant="ghost" icon={theme === "dark" ? SunIcon : MoonIcon} aria-label={themeLabel} title={themeLabel} onClick={toggleTheme} />
          {info.authEnabled && (
            <>
              <span className="ml-1 hidden max-w-[140px] truncate font-mono text-xs text-kumo-subtle sm:inline">{info.userName}</span>
              <Button size="sm" variant="outline" onClick={() => location.assign("/auth/logout")}>
                Sair
              </Button>
            </>
          )}
        </div>
      </div>
    </header>
  );
}

// Excluir pede um segundo clique; sair do botão desfaz a confirmação.
function DeleteButton({ label, onDelete }: { label: string; onDelete: () => void }) {
  const [confirm, setConfirm] = useState(false);
  if (confirm) {
    return (
      <Button size="sm" variant="destructive" autoFocus onBlur={() => setConfirm(false)} onClick={onDelete}>
        Confirmar
      </Button>
    );
  }
  return <Button shape="square" variant="ghost" icon={TrashIcon} aria-label={label} title={label} onClick={() => setConfirm(true)} />;
}

const STATUS_BADGE = {
  pending: { variant: "warning", label: "transcrevendo" },
  error: { variant: "error", label: "erro" },
  completed: { variant: "success", label: "concluído" },
} as const;

// Versões antigas também gravavam imagens.
const MEDIA_TYPE: Record<string, string> = { audio: "áudio", image: "imagem" };

const languages = new Intl.DisplayNames("pt-BR", { type: "language" });

function decimal(n: number, digits: number) {
  return n.toLocaleString("pt-BR", { minimumFractionDigits: digits, maximumFractionDigits: digits });
}

function details(m: Media) {
  const minutes = Math.floor(m.audioSeconds / 60);
  const seconds = String(m.audioSeconds % 60).padStart(2, "0");
  return [
    m.audioSeconds > 0 && `${minutes}:${seconds}`,
    m.audioBytes > 0 && `${decimal(m.audioBytes / 1e6, 2)} MB`,
    m.status === "completed" && m.transcriptionSeconds > 0 && `transcrito em ${decimal(m.transcriptionSeconds, 1)} s`,
    // Alguns servidores devolvem o nome do idioma no lugar do código.
    /^[a-z]{2,3}$/.test(m.language) ? languages.of(m.language) : m.language,
  ]
    .filter(Boolean)
    .join(" · ");
}

type MediaRowProps = { media: Media; checked: boolean; onCheck: (on: boolean) => void; onDelete: () => void };

function MediaRow({ media: m, checked, onCheck, onDelete }: MediaRowProps) {
  return (
    <li className="flex items-center gap-3 border-b border-kumo-tint py-3 pr-2 pl-5 last:border-b-0">
      <Checkbox aria-label={`Selecionar o registro de ${m.senderName || m.senderPhone}, ${when(m.createdAt)}`} checked={checked} onCheckedChange={onCheck} />
      <div className="flex min-w-0 flex-1 flex-col gap-1 font-mono text-xs text-kumo-subtle">
        <span className="flex items-center gap-2">
          <Badge variant="neutral">{MEDIA_TYPE[m.mediaType] ?? m.mediaType}</Badge>
          <Badge variant={STATUS_BADGE[m.status].variant}>{STATUS_BADGE[m.status].label}</Badge>
        </span>
        <span className="truncate">
          {m.senderName || m.senderPhone} · {when(m.createdAt)}
        </span>
        <span>{details(m)}</span>
        {m.errorMessage && <span className="break-words text-kumo-danger">{m.errorMessage}</span>}
      </div>
      <DeleteButton label="Apagar este registro para sempre" onDelete={onDelete} />
    </li>
  );
}

function AccessDialog({ status, onClose, onChange }: { status: Status; onClose: () => void; onChange: () => void }) {
  const [phones, setPhones] = useState<Phone[]>([]);
  const loadPhones = () => api.phones().then(setPhones, showError);
  useEffect(() => {
    loadPhones();
  }, []);

  const run = (action: Promise<void>) =>
    action.then(() => {
      loadPhones();
      onChange();
    }, showError);

  return (
    <Dialog.Root open onOpenChange={(o) => !o && onClose()}>
      <Dialog size="lg" className="p-0">
        <div className="flex items-center border-b border-kumo-tint py-4 pr-4 pl-6">
          <Dialog.Title className="font-mono text-lg font-bold text-[var(--teksto-ink)]">Gerenciar acessos</Dialog.Title>
          <Dialog.Close render={(p) => <Button {...p} className="ml-auto" shape="square" variant="ghost" icon={XIcon} aria-label="Fechar" />} />
        </div>
        <div className="flex max-h-[70vh] flex-col gap-6 overflow-y-auto px-6 py-5">
          <section className="flex flex-col gap-2">
            <h2 className="rotulo">Pedidos pendentes</h2>
            {status.attempts.length === 0 ? (
              <p className="m-0 text-sm text-kumo-subtle">Nenhum pedido pendente.</p>
            ) : (
              <ul className="m-0 list-none p-0">
                {status.attempts.map((a) => (
                  <li key={a.id} className="flex min-h-12 items-center gap-2 border-t border-kumo-tint py-2">
                    <div className="flex min-w-0 flex-1 flex-col">
                      <span className="font-mono text-sm">{a.phoneNumber}</span>
                      <span className="truncate text-xs text-kumo-subtle">
                        {a.pushName || "Sem nome"} · {when(a.lastAttempt)}
                      </span>
                    </div>
                    <Button size="sm" variant="primary" icon={CheckIcon} onClick={() => run(api.allowAttempt(a.id))}>
                      Autorizar
                    </Button>
                    <Button size="sm" variant="outline" onClick={() => run(api.ignoreAttempt(a.id))}>
                      Ignorar
                    </Button>
                  </li>
                ))}
              </ul>
            )}
          </section>
          <section className="flex flex-col gap-2">
            <h2 className="rotulo">Telefones autorizados</h2>
            {phones.length === 0 ? (
              <p className="m-0 text-sm text-kumo-subtle">Nenhum telefone autorizado.</p>
            ) : (
              <ul className="m-0 list-none p-0">
                {phones.map((p) => (
                  <li key={p.id} className="flex min-h-12 items-center gap-2 border-t border-kumo-tint py-1">
                    <div className="flex min-w-0 flex-1 flex-col">
                      <span className="font-mono text-sm">{p.phoneNumber}</span>
                      <span className="truncate text-xs text-kumo-subtle">{p.description}</span>
                    </div>
                    <DeleteButton label={`Remover o acesso de ${p.phoneNumber} e apagar os registros desse telefone`} onDelete={() => run(api.deletePhone(p.id))} />
                  </li>
                ))}
              </ul>
            )}
          </section>
        </div>
      </Dialog>
    </Dialog.Root>
  );
}

// Sem conexão com o WhatsApp não há o que fazer no painel: o diálogo não fecha.
function PairingDialog({ qr, onReset }: { qr: string | null; onReset: () => Promise<void> }) {
  const [resetting, setResetting] = useState(false);
  async function reset() {
    setResetting(true);
    try {
      await api.resetWhatsApp();
      await onReset();
    } catch (e) {
      showError(e);
    } finally {
      setResetting(false);
    }
  }
  return (
    <Dialog.Root open>
      <Dialog size="base" className="flex flex-col items-center gap-4 p-6 text-center outline-none">
        <Dialog.Title className="font-mono text-lg font-bold text-[var(--teksto-ink)]">{qr ? "Conecte o WhatsApp" : "WhatsApp desconectado"}</Dialog.Title>
        {qr ? (
          <>
            <img src={`data:image/png;base64,${qr}`} alt="Código QR" width={256} height={256} className="rounded border border-kumo-hairline" />
            <Dialog.Description className="text-sm text-kumo-subtle">Escaneie o código QR com o WhatsApp do seu celular para conectar o bot.</Dialog.Description>
          </>
        ) : (
          <>
            <Dialog.Description className="text-sm text-kumo-subtle">
              O bot não está conectado: a sessão do WhatsApp expirou ou travou. Limpe a sessão. Depois, reinicie o bot para gerar um código QR novo.
            </Dialog.Description>
            <Button variant="destructive" loading={resetting} onClick={reset}>
              Limpar sessão
            </Button>
          </>
        )}
      </Dialog>
    </Dialog.Root>
  );
}

function Maintenance({ info }: { info: Info }) {
  return (
    <main className="mx-auto flex min-h-screen max-w-xl flex-col items-center justify-center gap-4 p-6 text-center">
      <WarningIcon size={48} className="text-kumo-danger" aria-hidden="true" />
      <h1 className="m-0 font-mono text-xl font-bold text-[var(--teksto-ink)]">Falha grave no banco de dados</h1>
      <p className="m-0 text-kumo-subtle">O TekstoBot não conseguiu atualizar o banco de dados.</p>
      <pre className="m-0 w-full overflow-x-auto rounded border border-kumo-hairline bg-kumo-base p-4 text-left font-mono text-xs whitespace-pre-wrap text-kumo-danger">{info.migrationError}</pre>
      <p className="m-0 text-left text-sm text-kumo-subtle">
        O TekstoBot desligou o bot do WhatsApp para proteger os dados. Para descobrir a causa, execute este comando no servidor:
      </p>
      <code className="w-full rounded border border-kumo-hairline bg-kumo-base p-2 text-left font-mono text-xs">journalctl -u tekstobot -n 50</code>
      <p className="m-0 font-mono text-xs text-kumo-inactive">TekstoBot v{info.version} · modo de manutenção</p>
    </main>
  );
}
