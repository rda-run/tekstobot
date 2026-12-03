// Cliente da API JSON do servidor Go (internal/ui/handlers.go).

export type Info = { version: string; migrationError: string; userName: string; authEnabled: boolean };
export type Attempt = { id: number; phoneNumber: string; pushName: string; lastAttempt: string };
export type Status = {
  connected: boolean;
  qr: string | null; // PNG em base64 do código de pareamento
  attempts: Attempt[];
  mediaRevision: string; // muda quando o histórico de mídias muda
};
export type Phone = { id: number; phoneNumber: string; description: string };
export type Media = {
  id: number;
  mediaType: string;
  senderPhone: string;
  senderName: string;
  status: "pending" | "error" | "completed";
  errorMessage: string;
  createdAt: string;
  // Zerados quando desconhecidos, como nos registros antigos.
  audioBytes: number;
  audioSeconds: number;
  transcriptionSeconds: number;
  language: string;
};

// Avisado quando a API responde 401, para a interface mostrar a tela de login.
let onUnauthorized: () => void = () => {};
export function whenUnauthorized(fn: () => void) {
  onUnauthorized = fn;
}

async function req<T>(method: string, path: string, body?: unknown): Promise<T> {
  const resp = await fetch(path, { method, body: JSON.stringify(body) }).catch(() => {
    throw new Error("O painel não conseguiu acessar o servidor. Verifique a sua conexão.");
  });
  if (resp.status === 401) {
    // A tela de login assume; a promessa fica pendente para ninguém mostrar aviso de erro.
    onUnauthorized();
    return new Promise<T>(() => {});
  }
  if (!resp.ok) throw new Error((await resp.text()).trim() || `O servidor respondeu com o erro ${resp.status}.`);
  if (resp.status === 204) return undefined as T;
  return resp.json();
}

export const api = {
  info: () => req<Info>("GET", "/api/info"),
  status: () => req<Status>("GET", "/api/status"),
  resetWhatsApp: () => req<void>("POST", "/api/whatsapp/reset"),
  phones: () => req<Phone[]>("GET", "/api/phones"),
  deletePhone: (id: number) => req<void>("DELETE", `/api/phones/${id}`),
  media: () => req<Media[]>("GET", "/api/media"),
  deleteMedia: (ids: number[]) => req<void>("POST", "/api/media/delete", ids),
  allowAttempt: (id: number) => req<void>("POST", `/api/attempts/${id}/allow`),
  ignoreAttempt: (id: number) => req<void>("DELETE", `/api/attempts/${id}`),
};
