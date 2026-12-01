## Purpose

Define como o app Android autentica o usuário, mantém a sessão renovável e oferece login biométrico, usando as rotas `/api/auth/mobile/*` da API.

## ADDED Requirements

### Requirement: Login e cadastro por e-mail e senha
O app SHALL permitir login e cadastro por e-mail e senha usando as rotas mobile da API e SHALL exibir a mensagem de erro devolvida pela API quando a operação falhar.

#### Scenario: Login válido
- **WHEN** o usuário informa e-mail e senha corretos
- **THEN** o app guarda a sessão e abre a tela inicial

#### Scenario: Credenciais inválidas
- **WHEN** a API responde com erro de credenciais
- **THEN** o app permanece no login e mostra a mensagem recebida

### Requirement: Armazenamento protegido dos tokens
O app SHALL guardar o refresh token cifrado com chave do Android Keystore e SHALL NOT gravar tokens em texto claro, em logs ou em backups do aparelho.

#### Scenario: Reabertura do app
- **WHEN** o app é fechado e aberto novamente com sessão válida
- **THEN** o app renova o access token pelo refresh token guardado e abre a tela inicial sem pedir senha

### Requirement: Renovação única de sessão após 401
O app SHALL anexar o access token a cada requisição, renovar a sessão uma única vez quando várias chamadas paralelas recebem 401 e repetir cada requisição no máximo uma vez.

#### Scenario: Chamadas paralelas expiradas
- **WHEN** três requisições simultâneas recebem 401
- **THEN** o app faz uma única chamada de refresh e repete as três com o novo token

#### Scenario: Refresh recusado
- **WHEN** a API recusa o refresh token
- **THEN** o app apaga a sessão local e volta para o login

### Requirement: Logout
O app SHALL revogar a sessão na API ao sair e SHALL apagar todos os dados de sessão locais, inclusive a credencial biométrica, mesmo que a chamada falhe.

#### Scenario: Logout sem rede
- **WHEN** o usuário sai e a API está inacessível
- **THEN** os dados locais de sessão são apagados e o app volta para o login

### Requirement: Login biométrico por credencial de aparelho
O app SHALL oferecer a ativação do login biométrico quando o aparelho tem biometria cadastrada, guardando o segredo da credencial protegido por autenticação biométrica, e SHALL trocá-la por uma sessão normal.

#### Scenario: Ativação
- **WHEN** o usuário autenticado ativa a biometria e confirma a identidade
- **THEN** o app cria a credencial na API e guarda o segredo protegido por biometria

#### Scenario: Login biométrico
- **WHEN** o usuário informa o e-mail da conta biométrica e confirma a identidade
- **THEN** o app troca a credencial por uma sessão e abre a tela inicial

#### Scenario: Credencial invalidada
- **WHEN** a biometria do aparelho muda ou a API responde 401 à credencial
- **THEN** o app apaga a credencial local e pede a senha

#### Scenario: Biometria indisponível
- **WHEN** o aparelho não tem hardware ou biometria cadastrada
- **THEN** o app não oferece o login biométrico
