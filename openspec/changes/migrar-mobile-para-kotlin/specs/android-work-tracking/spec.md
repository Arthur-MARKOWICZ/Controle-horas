## Purpose

Define o acompanhamento diário de ponto no app Android: dashboard do dia, registro de ponto, histórico com exportação e configuração da jornada, sempre com os cálculos feitos pela API.

## ADDED Requirements

### Requirement: Dashboard do dia
O app SHALL mostrar a data civil de hoje, os registros do dia, o saldo, a carga e a saída prevista exatamente como calculados pela API, sem recalcular regra de domínio no cliente.

#### Scenario: Dia com sessão aberta
- **WHEN** a API informa `nextAction` igual a `PAUSE_OR_EXIT`
- **THEN** o app mostra o estado "Em jornada" e oferece as ações de pausa e saída

#### Scenario: Dia com feriado
- **WHEN** a API informa um feriado de folga para hoje
- **THEN** o app mostra o aviso de que não há carga de trabalho prevista

### Requirement: Registro de ponto
O app SHALL registrar entrada, pausa, retorno e saída pela API e SHALL oferecer apenas a ação compatível com o `nextAction` recebido.

#### Scenario: Registro bem-sucedido
- **WHEN** o usuário toca na ação oferecida
- **THEN** o app envia o registro e atualiza o dashboard com a resposta

#### Scenario: Ponto já aberto
- **WHEN** a API responde 409 por ponto aberto
- **THEN** o app mostra a mensagem e recarrega o dashboard

### Requirement: Histórico paginado
O app SHALL listar o histórico por período com paginação e SHALL mostrar datas civis como `YYYY-MM-DD` convertidas para exibição em `pt-BR` e instantes no fuso `America/Sao_Paulo`.

#### Scenario: Carregar mais
- **WHEN** o usuário chega ao fim da lista e há mais registros
- **THEN** o app busca a próxima página e a acrescenta à lista

### Requirement: Exportação do histórico
O app SHALL baixar o histórico exportado pela API em Excel ou PDF para o período escolhido e SHALL abrir o seletor de compartilhamento do Android com o arquivo.

#### Scenario: Exportar PDF
- **WHEN** o usuário escolhe PDF para um período
- **THEN** o app baixa o arquivo autenticado e o oferece para compartilhar

#### Scenario: Erro em download
- **WHEN** a API responde com erro JSON ao download
- **THEN** o app mostra a mensagem do erro em vez de um arquivo inválido

### Requirement: Configuração da jornada
O app SHALL permitir ao usuário consultar e atualizar a própria carga diária e os dias da escala pela API.

#### Scenario: Atualizar carga diária
- **WHEN** o usuário salva uma nova carga diária válida
- **THEN** o app envia a atualização e mostra o dashboard com os valores recalculados pela API
