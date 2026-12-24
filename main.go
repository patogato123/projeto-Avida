package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"vida-artificial/internal/sim"
)

const fallbackUIHTML = `<!doctype html>
<html lang="pt-BR">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>VIDA — Simulador</title>
  <style>
    body { margin: 0; font-family: system-ui, sans-serif; background: #0b1014; color: #e6edf3; display: grid; grid-template-columns: 1fr 320px; height: 100vh; }
    canvas { width: 100%; height: 100%; display: block; background: #070b0e; }
    aside { padding: 16px; border-left: 1px solid #1f2933; overflow: auto; font-size: 14px; }
    button { padding: 8px 12px; margin-right: 6px; cursor: pointer; }
  </style>
</head>
<body>
  <canvas id="view" width="1200" height="800"></canvas>
  <aside>
    <h2>VIDA</h2>
    <div>
      <button id="toggle">Pausar</button>
      <button id="save">Salvar</button>
    </div>
    <pre id="stats">Carregando...</pre>
  </aside>
  <script>
    const canvas = document.getElementById('view');
    const ctx = canvas.getContext('2d');
    const statsEl = document.getElementById('stats');
    let paused = false;

    document.getElementById('toggle').onclick = () => {
      paused = !paused;
      document.getElementById('toggle').textContent = paused ? 'Retomar' : 'Pausar';
    };
    document.getElementById('save').onclick = () => fetch('/api/save', { method: 'POST' });

    function render(data) {
      statsEl.textContent = JSON.stringify(data.stats, null, 2);
      ctx.clearRect(0, 0, canvas.width, canvas.height);
      const sx = canvas.width / Math.max(1, data.config.world_width);
      const sy = canvas.height / Math.max(1, data.config.world_height);

      for (const p of (data.patches || [])) {
        ctx.fillStyle = 'rgba(74, 222, 128, 0.35)';
        ctx.beginPath();
        ctx.arc(p.x * sx, p.y * sy, 3, 0, Math.PI * 2);
        ctx.fill();
      }
      for (const c of (data.cells || [])) {
        const hue = (c.genome && typeof c.genome.color_hue === 'number') ? c.genome.color_hue : 180;
        const size = (c.genome && typeof c.genome.body_size === 'number') ? c.genome.body_size : 5;
        ctx.fillStyle = 'hsl(' + hue + ', 80%, 60%)';
        ctx.beginPath();
        ctx.arc(c.x * sx, c.y * sy, Math.max(2, size * 0.45), 0, Math.PI * 2);
        ctx.fill();
      }
    }

    async function loop() {
      const endpoint = paused ? '/api/state' : '/api/tick';
      const method = paused ? 'GET' : 'POST';
      try {
        const res = await fetch(endpoint, { method });
        if (res.ok) {
          render(await res.json());
        }
      } catch (_) {}
      setTimeout(loop, 60);
    }
    loop();
  </script>
</body>
</html>`

func loadConfig(path string) sim.Config {
	cfg := sim.DefaultConfig()
	if path == "" {
		return cfg
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		log.Printf("config %s não encontrada (%v), usando padrão", path, err)
		return cfg
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		log.Printf("config %s inválida (%v), usando padrão", path, err)
		return sim.DefaultConfig()
	}
	return cfg
}

func main() {
	configPath := flag.String("config", "", "arquivo JSON de configuração (opcional)")
	savePath := flag.String("save", "vida-save.json", "arquivo de save")
	addr := flag.String("addr", "127.0.0.1:8080", "endereço HTTP da interface web")
	uiMode := flag.Bool("ui", true, "iniciar interface web em -addr")
	maxTicks := flag.Uint64("ticks", 0, "limite de ticks no modo CLI (0 = infinito)")
	logEvery := flag.Uint64("log-every", 25, "intervalo de log no terminal")
	saveEvery := flag.Uint64("save-every", 200, "intervalo de auto-save")
	tickDelay := flag.Duration("delay", 0, "pausa opcional entre ticks (ex: 10ms)")
	flag.Parse()

	if *savePath == "" {
		log.Fatal("caminho de save inválido: --save não pode ser vazio")
	}

	var (
		world *sim.World
		err   error
	)

	if info, statErr := os.Stat(*savePath); statErr == nil && !info.IsDir() {
		world, err = sim.Load(*savePath)
		if err != nil {
			log.Printf("save %s inválido (%v), criando mundo novo", *savePath, err)
			world = nil
		}
	}
	if world == nil {
		cfg := loadConfig(*configPath)
		world, err = sim.New(cfg)
		if err != nil {
			log.Fatal(err)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var (
		mu        sync.Mutex
		lastSaved uint64
	)

	if *uiMode {
		writeState := func(w http.ResponseWriter, advance bool) {
			mu.Lock()
			if advance {
				world.Step()
			}
			payload := struct {
				Config  sim.Config  `json:"config"`
				Stats   sim.Stats   `json:"stats"`
				Cells   []sim.Cell  `json:"cells"`
				Patches []sim.Patch `json:"patches"`
			}{
				Config:  world.Config,
				Stats:   world.Stats,
				Cells:   world.Cells,
				Patches: world.Patches,
			}
			mu.Unlock()

			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(payload)
		}

		mux := http.NewServeMux()
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(fallbackUIHTML))
		})
		mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
			writeState(w, false)
		})
		mux.HandleFunc("/api/tick", func(w http.ResponseWriter, r *http.Request) {
			writeState(w, true)
		})
		mux.HandleFunc("/api/save", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				http.Error(w, "método não permitido", http.StatusMethodNotAllowed)
				return
			}
			mu.Lock()
			err := world.Save(*savePath)
			if err == nil {
				lastSaved = world.Stats.Tick
			}
			mu.Unlock()
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})

		srv := &http.Server{Addr: *addr, Handler: mux}
		go func() {
			log.Printf("VIDA UI em http://%s (save=%s)", *addr, *savePath)
			if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				log.Printf("erro no servidor HTTP: %v", err)
				stop()
			}
		}()

		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	} else {
		log.Printf("VIDA iniciado (save=%s, pop=%d, orgs=%d, multi=%d)",
			*savePath, world.Stats.Population, world.Stats.Organisms, world.Stats.Multicellular)

		var steps uint64
		for ctx.Err() == nil {
			if *maxTicks > 0 && steps >= *maxTicks {
				break
			}

			mu.Lock()
			world.Step()
			tick := world.Stats.Tick
			stats := world.Stats
			mu.Unlock()
			steps++

			if *logEvery > 0 && tick%*logEvery == 0 {
				fmt.Printf("tick=%d pop=%d orgs=%d multi=%d births=%d deaths=%d energy=%.1f gen=%.2f\n",
					stats.Tick, stats.Population, stats.Organisms, stats.Multicellular, stats.Births, stats.Deaths, stats.MeanEnergy, stats.MeanGeneration)
			}

			if *saveEvery > 0 && tick%*saveEvery == 0 && tick != lastSaved {
				mu.Lock()
				saveErr := world.Save(*savePath)
				if saveErr == nil {
					lastSaved = world.Stats.Tick
				}
				mu.Unlock()
				if saveErr != nil {
					log.Printf("erro no auto-save: %v", saveErr)
				}
			}

			if *tickDelay > 0 {
				timer := time.NewTimer(*tickDelay)
				select {
				case <-ctx.Done():
					timer.Stop()
				case <-timer.C:
				}
			}
		}
	}

	mu.Lock()
	tick := world.Stats.Tick
	var saveErr error
	if tick != lastSaved {
		saveErr = world.Save(*savePath)
	}
	mu.Unlock()

	if saveErr != nil {
		log.Printf("erro ao salvar ao sair: %v", saveErr)
	} else if tick != lastSaved {
		log.Printf("salvo em %s no tick %d", *savePath, tick)
	}
}
