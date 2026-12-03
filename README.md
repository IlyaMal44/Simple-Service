# Simple-Service: High-load Go microservice with real-time analytics

Микросервис на Go для потоковой обработки метрик IoT. Архитектура построена на базе горутин и каналов для неблокирующей обработки входящих данных. Реализована статистическая аналитика: скользящее среднее по окну из 50 событий и детектор аномалий на основе z-score (порог >2σ). Redis используется как общий стейт и кэш для ответов, Prometheus — для сбора метрик. Развертывание — в Kubernetes с настроенными HPA (масштабирование по CPU) и NGINX Ingress

## Локально

```bash
go test -v -count=1 .
go run . 
```

`POST /api/metrics` принимает `{"timestamp":"...","cpu":30,"rps":100}`. `GET /analyze` отдаёт среднее и флаг аномалии. `GET /metrics` — Prometheus.

## Кластер

```bash
minikube start --cpus=4 --memory=6g
minikube addons enable ingress
minikube addons enable metrics-server
docker build -t go-service:latest .
minikube image load go-service:latest
kubectl apply -f k8s/configmap.yaml -f k8s/deployment.yaml -f k8s/service.yaml -f k8s/ingress.yaml -f k8s/hpa.yaml
helm install redis oci://registry-1.docker.io/bitnamicharts/redis -f k8s/redis-values.yaml
kubectl apply -f k8s/servicemonitor.yaml -f k8s/prometheusrule.yaml -f k8s/grafana-dashboards.yaml
```

Prometheus, Grafana и Alertmanager в этом Minikube уже стояли (kube-prometheus-stack). Сервис к ним подключен через ServiceMonitor, дашборды подхватываются из ConfigMap

Grafana: `kubectl port-forward -n monitoring svc/prometheus-grafana 3000:80`, логин `admin`, пароль `Sentiment-Lab-2026`.
