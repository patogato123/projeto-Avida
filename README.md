# 🌱 VIDA — Simulador de Vida Artificial

**Um universo artificial onde a vida surge, evolui, compete e se transforma.**

VIDA é um projeto de simulação de vida artificial desenvolvido em Go. Seu objetivo é criar um ecossistema virtual no qual criaturas possuem genética própria, redes neurais individuais, comportamentos emergentes e capacidade de evoluir através das gerações.

Em vez de definir antecipadamente como cada espécie deve se comportar, VIDA busca criar as condições para que comportamentos, adaptações e relações ecológicas apareçam naturalmente a partir das interações entre os organismos e o ambiente.

---

## 🌎 O Universo

O mundo de VIDA é um ambiente dinâmico onde cada criatura precisa lidar com as condições necessárias para sobreviver.

Os organismos podem:

- Procurar e consumir recursos.
- Explorar o ambiente.
- Competir por energia.
- Fugir de ameaças.
- Caçar e ser caçados.
- Reproduzir-se e transmitir características hereditárias.
- Sofrer mutações genéticas.
- Desenvolver diferentes características físicas e comportamentais.
- Formar estruturas multicelulares através de ligações persistentes entre células.

A sobrevivência não é garantida. Populações podem crescer, diminuir, sofrer mudanças evolutivas ou desaparecer completamente.

## 🧬 Genética e Evolução

Cada criatura possui características hereditárias que influenciam sua existência.

Entre elas:

- Tamanho e proporções corporais.
- Velocidade e aceleração.
- Eficiência metabólica.
- Eficiência digestiva.
- Alcance sensorial.
- Resistência.
- Capacidade reprodutiva.
- Pigmentação e características visuais.

As mutações podem produzir diferenças entre indivíduos, enquanto a reprodução e a seleção natural influenciam quais características permanecem nas gerações seguintes.

## 🧠 Redes Neurais Individuais

Cada criatura possui seu próprio cérebro artificial, representado por uma rede neural.

As redes recebem informações do ambiente e produzem respostas que influenciam o comportamento.

O sistema inclui:

- Sensores ambientais.
- Neurônios e conexões mutáveis.
- Pesos sinápticos hereditários.
- Estado recorrente e memória interna.
- Mutação da estrutura neural.
- Herança de características neurais.

As criaturas não recebem comportamentos específicos de espécies predefinidas. Suas respostas são produzidas por suas próprias redes neurais.

## 🦠 Multicelularidade

Uma das características do projeto é a possibilidade de células permanecerem conectadas após a reprodução.

Essas conexões possuem propriedades físicas, como resistência, elasticidade e integridade.

Com isso, podem surgir organismos formados por múltiplas células.

O sistema permite:

- Formação de organismos multicelulares.
- Ligações persistentes entre células.
- Movimento influenciado pelas conexões.
- Fragmentação após rompimentos ou morte celular.
- Diferentes especializações celulares.
- Organização de células em estruturas maiores.

A multicelularidade é tratada como parte da dinâmica evolutiva do universo, não como uma classe de criatura previamente definida.

## ⚔️ Ecossistema e Interações

O ambiente possui diferentes mecanismos ecológicos:

- Recursos energéticos finitos e renováveis.
- Distribuição espacial de alimentos.
- Variações sazonais.
- Predação.
- Infecções virais.
- Parasitismo.
- Decomposição de organismos mortos.
- Competição e mortalidade.

A matéria orgânica dos organismos mortos pode retornar ao ambiente através da decomposição, participando novamente do ciclo ecológico.

## 📊 Interface e Observação

VIDA possui uma interface visual para acompanhar o desenvolvimento do universo.

Entre os recursos de observação estão:

- Visualização do ambiente em tempo real.
- Estatísticas populacionais.
- Monitoramento de organismos.
- Inspeção genética e neural.
- Histórico de linhagens.
- Acompanhamento de mutações.
- Métricas ecológicas.
- Diagnósticos de comportamento e sobrevivência.

O objetivo é permitir observar não apenas indivíduos, mas também as transformações do ecossistema ao longo do tempo.

---

## 🛠️ Tecnologias

- **Go** — motor principal da simulação.
- **HTML, CSS e JavaScript** — interface visual.
- **Canvas** — renderização do ambiente.
- **JSON** — configuração e persistência dos experimentos.
- **Redes neurais artificiais** — controle comportamental dos organismos.

## 🚀 Executando o projeto

### Requisitos

- Go 1.23 ou superior.
- Navegador moderno.
- Sistema operacional Linux, Windows ou macOS.

### Clonar o repositório

```bash
git clone https://github.com/SEU-USUARIO/VIDA.git
cd VIDA
```

### Executar os testes

```bash
go test ./...
```

### Iniciar a interface

```bash
go run ./cmd/vida-ui -config config.json -save vida-save.json
```

Depois, abra no navegador:

```text
http://127.0.0.1:8080
```

### Executar pelo terminal

```bash
go run ./cmd/vida -config config.json -save vida-save.json
```

---

## 💾 Salvamentos e Experimentos

O projeto possui sistema de persistência para continuar simulações em andamento.

A versão 0.10 utiliza o formato de salvamento v10 e mantém mecanismos de migração para versões anteriores.

Também existem ferramentas para executar experimentos com sementes controladas e realizar benchmarks do motor.

## 📌 Estado do Projeto

**Versão atual: v0.10**

VIDA está em desenvolvimento experimental.

A versão atual reúne:

- Genética funcional.
- Redes neurais individuais.
- Evolução hereditária.
- Ecologia dinâmica.
- Predação e parasitismo.
- Decomposição.
- Multicelularidade.
- Sistema de linhagens.
- Ferramentas de diagnóstico e experimentação.

Ainda existem limitações, especialmente na aprendizagem neural durante a vida, na complexidade das interações ecológicas e na demonstração de comportamentos adaptativos robustos.

O projeto continua sendo desenvolvido para investigar sistemas de vida artificial e evolução emergente.

---

## 🎯 Filosofia do Projeto

A proposta central de VIDA é simples:

**Criar um universo, estabelecer suas regras e observar o que acontece quando a vida precisa encontrar seus próprios caminhos.**

Não existe um destino evolutivo obrigatório. Não existe uma espécie predeterminada que precisa dominar o mundo.

Cada organismo faz parte de um sistema dinâmico no qual sobrevivência, reprodução, mutação e interação ambiental determinam o que acontece ao longo das gerações.

---

*VIDA — Um pequeno universo, infinitas possibilidades evolutivas.* 🌱
