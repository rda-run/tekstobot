# TekstoBot 🤖

O **TekstoBot** é um serviço para WhatsApp que usa inteligência artificial para
transcrever áudio em texto (**STT**, _speech to text_). O TekstoBot funciona com
servidores Whisper locais e com o Cloudflare Workers AI.

## 🚀 Funcionalidades

- **Transcrição de áudio:** o bot recebe mensagens de voz e responde com o texto.
  A transcrição usa o Whisper local ou o Cloudflare Workers AI
  (`whisper-large-v3-turbo`).
- **Painel administrativo:** a interface web gerencia os telefones autorizados,
  mostra o histórico e indica o estado da conexão.
- **Lista de autorizados:** o bot só transcreve áudios de telefones autorizados no
  banco de dados.
- **Processamento assíncrono:** cada áudio é transcrito em uma goroutine própria.
  Por isso, o bot continua respondendo durante as transcrições.

## 🛠️ Tecnologias

- **Linguagem:** [Go (Golang)](https://go.dev/)
- **Banco de dados:** [PostgreSQL](https://www.postgresql.org/)
- **Integração com o WhatsApp:** [whatsmeow](https://github.com/tulir/whatsmeow)
- **IA (STT):**
  [faster-whisper-server](https://github.com/fedirz/faster-whisper-server) (via
  Podman ou Docker) ou [Cloudflare Workers AI](https://developers.cloudflare.com/workers-ai/)
- **Frontend:** React com componentes [Kumo](https://kumo-ui.com/) e
  [Tailwind CSS](https://tailwindcss.com/). O Vite gera o build (`web/`), e o
  binário embute o resultado.

## 📋 Pré-requisitos

1. **Go** instalado (a versão mínima está no `go.mod`).
2. **PostgreSQL** em execução na máquina local.
3. **Podman** (ou Docker), para usar o servidor Whisper local.
4. **Node.js 22.12+** e npm, para gerar o build da interface web. O Node.js só é
   necessário no build, porque o binário embute o resultado.
5. Para usar o Cloudflare: conta no Cloudflare com o Workers AI ativado, ID da
   conta e token de API.

### 🔧 Prepare a aceleração por GPU (adicional para Podman no AlmaLinux/RHEL)

Estes passos dão ao servidor de transcrição (`make whisper`) acesso nativo à GPU
pelo Podman, com mapeamento CDI:

1. **Adicione o repositório oficial da NVIDIA**:

   ```bash
   curl -s -L https://nvidia.github.io/libnvidia-container/stable/rpm/nvidia-container-toolkit.repo | \
     sudo tee /etc/yum.repos.d/nvidia-container-toolkit.repo
   ```

2. **Instale o Toolkit**:

   ```bash
   sudo dnf install -y nvidia-container-toolkit
   ```

3. **Gere os descritores de hardware (CDI)** para o Podman reconhecer o ambiente:

   ```bash
   sudo mkdir -p /etc/cdi
   sudo nvidia-ctk cdi generate --output=/etc/cdi/nvidia.yaml
   ```

## ⚙️ Configuração

1. Clone o repositório:

   ```bash
   git clone <repo-url>
   cd tekstobot
   ```

2. Configure as variáveis de ambiente:

   ```bash
   cp .env.example .env
   # Edite o arquivo .env com as credenciais do seu banco de dados
   ```

### Configure o backend de transcrição

O TekstoBot aceita dois backends de transcrição:

- `TRANSCRIBER_BACKEND=local` (padrão): usa o `WHISPER_URL`.
- `TRANSCRIBER_BACKEND=cloudflare`: usa o endpoint
  `@cf/openai/whisper-large-v3-turbo` do Cloudflare Workers AI.

Exemplo de configuração local:

```bash
TRANSCRIBER_BACKEND=local
WHISPER_URL=http://localhost:8000
WHISPER_HEALTH_INTERVAL=30
```

Exemplo de configuração com o Cloudflare:

```bash
TRANSCRIBER_BACKEND=cloudflare
CLOUDFLARE_ACCOUNT_ID=<id-da-sua-conta>
CLOUDFLARE_API_TOKEN=<seu-token-de-api>
# Código de idioma ISO 639-1 (opcional). Deixe vazio para detectar o idioma automaticamente.
CLOUDFLARE_WHISPER_LANGUAGE=en
```

Com o backend `cloudflare`, as variáveis `CLOUDFLARE_ACCOUNT_ID` e
`CLOUDFLARE_API_TOKEN` são obrigatórias. O TekstoBot valida as duas ao iniciar.

### Autenticação (OIDC)

O TekstoBot usa OpenID Connect (OIDC) para proteger o painel administrativo. A
autenticação vem desativada (`OIDC_ENABLED=false`). Com a autenticação ativada,
todos os dados exigem uma sessão válida.

#### Variáveis de configuração

- `OIDC_ENABLED`: use `true` para ativar a autenticação.
- `OIDC_ISSUER_URL`: URL base do seu provedor OIDC.
- `OIDC_CLIENT_ID`: Client ID gerado pelo seu provedor.
- `OIDC_CLIENT_SECRET`: Client Secret gerado pelo seu provedor.
- `OIDC_REDIRECT_URL`: URL de callback (exemplo: `http://localhost:8080/auth/callback`).
- `OIDC_SESSION_TTL`: duração da sessão, em horas (padrão: `24`).

#### Exemplo com o Pocket ID

Para usar o [Pocket ID](https://pocket-id.org/) como provedor:

1. Crie um cliente na administração do Pocket ID.
2. Preencha o campo **Redirect URL** com o endereço de callback do seu TekstoBot.
3. Adicione estas linhas ao seu `.env`:

```env
OIDC_ENABLED=true
OIDC_ISSUER_URL=https://id.yourdomain.com
OIDC_CLIENT_ID=0123456789abcdef
OIDC_CLIENT_SECRET=your_pocket_id_secret
OIDC_REDIRECT_URL=http://localhost:8080/auth/callback
OIDC_SESSION_TTL=24
```

## 🏃 Como executar

O projeto usa um `Makefile` para simplificar os comandos comuns:

1. **Migrações:** nenhuma ação é necessária. O bot aplica as migrações pendentes
   ao iniciar.

2. **Inicie o Whisper (IA de áudio, só para o backend local):**

   ```bash
   make whisper
   ```

3. **Execute o bot:**

   ```bash
   make run
   ```

4. **Acesse o painel:** abra `http://localhost:8080` no navegador. Se o seu `.env`
   define outra porta, use a porta do `.env`.

## 📖 Comandos do Makefile

Execute `make` para ver a lista de comandos disponíveis.

Para desenvolver a interface com recarga automática:

1. Mantenha o `make run` em execução.
2. Execute `cd web && npm run dev` em outro terminal.
3. Abra `http://localhost:5173`.

## Notas sobre o backend Cloudflare

- Endpoint usado pelo TekstoBot:
  `POST /client/v4/accounts/{ACCOUNT_ID}/ai/run/@cf/openai/whisper-large-v3-turbo`
- Autenticação: `Authorization: Bearer <CLOUDFLARE_API_TOKEN>`
- Formato de entrada: bytes do áudio codificados em base64.

### Limites e cotas

O Cloudflare define os limites e os preços do Workers AI e pode alterar esses
valores. Na data em que este texto foi escrito:

- O limite padrão do reconhecimento automático de fala era de 720 requisições por
  minuto.
- O Cloudflare cobrava o `whisper-large-v3-turbo` por minuto de áudio.

Consulte sempre os valores atuais na documentação do Cloudflare:

- [Limites do Workers AI](https://developers.cloudflare.com/workers-ai/platform/limits)
- [Página do modelo whisper-large-v3-turbo](https://developers.cloudflare.com/workers-ai/models/whisper-large-v3-turbo/)

### Solução de problemas (modo Cloudflare)

- **O bot não inicia porque faltam credenciais do Cloudflare:** defina
  `CLOUDFLARE_ACCOUNT_ID` e `CLOUDFLARE_API_TOKEN`.
- **Erros 401 ou 403:** verifique a validade do token, os escopos do token e o ID
  da conta.
- **Erros 429 (limite de requisições):** o número de requisições passou do limite.
  Configure novas tentativas com espera crescente (_retry/backoff_) no seu fluxo de
  implantação e monitore o uso.
- **Erros de transcrição na interface:** o histórico guarda e mostra os erros
  detalhados do backend para ajudar no diagnóstico.

## 📦 Implantação em produção (RPM + Quadlets)

Em produção, no AlmaLinux/RHEL, instale o TekstoBot como pacote RPM. O pacote
executa o bot como serviço do **systemd** e o Whisper local como **Quadlet do
Podman**.

### 1. Requisitos para gerar o pacote

Instale o utilitário `nfpm`, que gera o pacote:

```bash
# Exemplo de instalação do nfpm (ferramenta escrita em Go)
go install github.com/goreleaser/nfpm/v2/cmd/nfpm@latest
```

### 2. Gere e instale o pacote

```bash
# Compile o binário otimizado e gere o RPM
make package

# Instale o pacote gerado
sudo dnf install ./tekstobot-*.rpm
```

### 3. Configuração automática da GPU

O script de pós-instalação do RPM detecta se a máquina tem suporte a NVIDIA.

- **Com GPU:** o Whisper inicia com a imagem `cuda` e o mapeamento CDI.
- **Sem GPU:** o Whisper inicia no modo `cpu`.

### 4. Inicialização dos serviços

O systemd gerencia os serviços. A cada `start` ou `restart` do `tekstobot`, o
systemd lê `TRANSCRIBER_BACKEND` em `/etc/tekstobot.env`. Nenhum passo separado de
sincronização é necessário:

- **`TRANSCRIBER_BACKEND=local`:** o systemd inicia o serviço Whisper do Podman
  junto com o bot.
- **`TRANSCRIBER_BACKEND=cloudflare`:** o systemd para o serviço Whisper local, e o
  bot não usa esse serviço. Configure as credenciais do Cloudflare no mesmo arquivo.

```bash
# Configure o .env (obrigatório antes de iniciar)
sudo cp /etc/tekstobot.env.example /etc/tekstobot.env
sudo vi /etc/tekstobot.env

# Ative e inicie o TekstoBot
sudo systemctl enable --now tekstobot

# Acompanhe os logs
sudo journalctl -u tekstobot -f
```

Depois de alterar `TRANSCRIBER_BACKEND` ou outra configuração, execute
`sudo systemctl restart tekstobot` para aplicar a mudança.

## 📄 Licença

Este projeto usa a licença MIT. Veja os detalhes no arquivo [LICENSE](LICENSE).
