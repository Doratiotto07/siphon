# AGENTS.md — Siphon

Instruções obrigatórias para qualquer agente de IA que trabalhar neste repositório (`Doratiotto07/siphon`).

## Leitura Obrigatória / Required Reading
- **Instalar, iniciar o backend ou orientar o usuário a instalar a extensão no navegador (Manifest V3):**
  Leia e siga obrigatoriamente **`skills/siphon-install/SKILL.md`** (bilíngue: Português e Inglês).
- **Usar o Siphon via MCP:** compile `backend/cmd/mcp` (`go build -o "bin/siphon-mcp.exe" "./cmd/mcp"`) e use as ferramentas `siphon_health`, `siphon_inspect`, `siphon_download_media` e `siphon_download_image` apontando para `http://127.0.0.1:8787`.
- Sempre responda no idioma do usuário (PT-BR ou English).

## Regras deste Repositório
- **CI/CD e Segurança:** neste projeto, todo o CI/CD, anti-malware, SAST (Semgrep, Gitleaks, Trivy, CodeQL), validação de imagens/links e proteção de PR rodam **exclusivamente no GitHub Actions** (`.github/workflows/security-ci.yml` e `.github/workflows/codeql.yml`). Não recrie scripts de VM do Guara.run neste repositório.
- **Alterações na `main`:** a branch `main` é protegida (exige Pull Request, todos os 4 checks verdes e aprovação do `@Doratiotto07`). Crie uma branch nova e abra PR em vez de fazer push direto na `main`.
- **Segurança do backend:** manter o servidor escutando apenas em `127.0.0.1:8787`, sem abrir `0.0.0.0`, sem aceitar origens web arbitrárias no CORS e sem executar comandos via shell.
- **Aspas em comandos:** envolver sempre caminhos, variáveis e argumentos em aspas nos exemplos para CMD, PowerShell e Bash.
- **Verificação antes de concluir:** rodar `gofmt`, `go vet "./..."`, `go test "./..."` em `backend/`, `node --check` nos arquivos JS da `extension/` e `node ".github/scripts/security-guard.mjs"`.
