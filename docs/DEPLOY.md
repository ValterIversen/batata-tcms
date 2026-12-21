# Instalação e manutenção

Tudo o que o Batata TCMS guarda fica em um diretório só: o banco (`batata.db`) e
os anexos (`attachments/`). Instalar é subir um binário; migrar de servidor é
copiar esse diretório.

- [Docker, na sua máquina ou rede interna](#docker-na-sua-máquina-ou-rede-interna)
- [Docker com domínio e HTTPS](#docker-com-domínio-e-https)
- [Binário com systemd](#binário-com-systemd)
- [Atrás de outro proxy](#atrás-de-outro-proxy)
- [E-mail](#e-mail)
- [Atualizar](#atualizar)
- [Backup e restauração](#backup-e-restauração)
- [Perdi a senha do Root](#perdi-a-senha-do-root)
- [Ambiente de teste isolado](#ambiente-de-teste-isolado)

## Docker, na sua máquina ou rede interna

```bash
git clone https://github.com/ValterIversen/batata-tcms.git
cd batata-tcms
docker compose up -d
```

Abra `http://localhost:8080` e preencha a configuração inicial. Na rede interna,
use o IP da máquina no lugar de `localhost`.

Outra porta: `BATATA_BIND=9000 docker compose up -d`.

## Docker com domínio e HTTPS

Uma VPS pequena (1 vCPU e 1 GB de memória) basta.

1. Aponte o domínio para o IP do servidor e libere as portas 80 e 443.
2. Copie o exemplo de configuração e troque o domínio:

   ```bash
   cp .env.example .env
   nano .env
   ```

3. Suba:

   ```bash
   docker compose up -d
   ```

O Caddy emite e renova o certificado sozinho. Faça a configuração inicial logo
depois de subir: até lá, quem abrir o endereço pode criar a conta Root.

## Binário com systemd

```bash
sudo useradd --system --home /var/lib/batata --create-home batata
sudo curl -fL https://github.com/ValterIversen/batata-tcms/releases/latest/download/batata-linux-amd64 \
  -o /usr/local/bin/batata
sudo chmod +x /usr/local/bin/batata
```

Crie `/etc/systemd/system/batata.service`:

```ini
[Unit]
Description=Batata TCMS
After=network-online.target

[Service]
User=batata
Environment=BATATA_DATA_DIR=/var/lib/batata
Environment=BATATA_URL=https://tcms.suaempresa.com
ExecStart=/usr/local/bin/batata
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl enable --now batata
```

## Atrás de outro proxy

Encaminhe para a porta 8080 e informe `BATATA_URL` com o endereço público: com
`https://`, os cookies passam a exigir HTTPS. No nginx, libere o tamanho dos
anexos:

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    client_max_body_size 101m;
}
```

## E-mail

Opcional. Sem e-mail, o Root gera uma senha temporária para quem esqueceu a sua.
Com e-mail, aparece o "Esqueci minha senha" na tela de login.

| Variável | Exemplo |
|---|---|
| `BATATA_SMTP_HOST` | `smtp.exemplo.com:587` |
| `BATATA_SMTP_USER` | `tcms@suaempresa.com` |
| `BATATA_SMTP_PASSWORD` | a senha ou chave do provedor |
| `BATATA_SMTP_FROM` | `Batata TCMS <tcms@suaempresa.com>` |

`BATATA_URL` também é necessária, porque o e-mail leva um link para o sistema.

## Atualizar

Faça um backup e troque a versão. O banco se atualiza sozinho na subida.

```bash
# Docker
docker compose pull && docker compose up -d

# Docker, construindo a partir do código
git pull && docker compose up -d --build
```

No binário, baixe a versão nova por cima e rode `sudo systemctl restart batata`.

Voltar para uma versão anterior exige restaurar o backup feito antes da
atualização.

## Backup e restauração

O backup leva o banco e os anexos, e roda com o sistema no ar.

```bash
# Docker
docker compose exec -T batata /batata backup - > batata-$(date +%F).tar.gz

# Binário
sudo -u batata BATATA_DATA_DIR=/var/lib/batata batata backup /var/lib/batata/batata-$(date +%F).tar.gz
```

Para um backup diário, coloque o comando no cron e copie o arquivo para fora do
servidor:

```cron
0 3 * * * cd /opt/batata-tcms && docker compose exec -T batata /batata backup - > /backups/batata-$(date +\%F).tar.gz
```

Restaurar **substitui** os dados atuais:

```bash
# Docker
docker compose stop batata
docker run --rm -i -v batata-tcms_batata-data:/data alpine \
  sh -c 'rm -rf /data/* && tar xzf - -C /data && chown -R 65532:65532 /data' < batata-2026-01-31.tar.gz
docker compose start batata

# Binário
sudo systemctl stop batata
sudo -u batata sh -c 'rm -rf /var/lib/batata/batata.db* /var/lib/batata/attachments'
sudo tar xzf batata-2026-01-31.tar.gz -C /var/lib/batata
sudo chown -R batata: /var/lib/batata
sudo systemctl start batata
```

O nome do volume segue a pasta do projeto; confira com `docker volume ls`.

Teste a restauração de vez em quando: um backup que nunca foi aberto não é
garantia de nada.

## Perdi a senha do Root

Sem argumento, o comando lista as contas. Com o e-mail, gera uma senha
temporária, e a troca é obrigatória no próximo login.

```bash
# Docker
docker compose exec batata /batata reset-password
docker compose exec batata /batata reset-password voce@suaempresa.com

# Binário
sudo -u batata BATATA_DATA_DIR=/var/lib/batata batata reset-password voce@suaempresa.com
```

## Ambiente de teste isolado

Esta parte é sobre o sistema que você testa, não sobre o Batata. Os casos de
teste mostram login e senha das **contas de teste**, e um agente de IA pode usar
essas contas para criar, alterar e apagar dados. Por isso, recomendamos um
ambiente só para testes:

1. **Separado da produção.** Outro servidor, outro banco e outras chaves. Nada
   que aconteça nele pode chegar a um cliente.
2. **Sem dados pessoais.** Se a base for uma cópia da produção, troque nome,
   e-mail, telefone, documento e endereço por valores fictícios antes de liberar
   o acesso.
3. **Com uma senha de teste para todos.** Na mesma carga, defina uma senha única
   para os usuários da base. Assim, qualquer um deles serve para testar, e
   nenhuma senha real fica guardada ali.
4. **Sem efeitos externos.** Desligue o envio de e-mail, SMS e notificações, e
   use o modo de testes do meio de pagamento.
5. **Fácil de refazer.** Automatize os passos acima e recrie a base de tempos em
   tempos, para os testes não dependerem de dados já alterados.

As senhas das contas de teste ficam legíveis no banco do Batata e nos backups
dele, para que a equipe consiga usá-las. **Nunca cadastre uma senha de produção.**
