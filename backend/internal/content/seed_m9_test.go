package content

import "strings"

// Reference solutions for Module 9 (Ingress and external access).

const shopIngressWithAPI = `apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: shop
spec:
  ingressClassName: nginx
  rules:
    - host: shop.example.com
      http:
        paths:
          - path: /api
            pathType: Prefix
            backend:
              service:
                name: api
                port:
                  number: 80
          - path: /
            pathType: Prefix
            backend:
              service:
                name: web
                port:
                  number: 80
`

var shopIngressTLS = strings.Replace(shopIngressWithAPI, "  ingressClassName: nginx\n", "  ingressClassName: nginx\n  tls:\n    - hosts:\n        - shop.example.com\n      secretName: shop-tls\n", 1)

func init() {
	for k, v := range map[string]map[string][]step{
		"service-exposure": {
			"nodeport":     {c("kubectl expose deployment web --name=web-nodeport --type=NodePort --port=80")},
			"loadbalancer": {c("kubectl expose deployment web --name=web-lb --type=LoadBalancer --port=80")},
		},
		"ingress-controllers": {
			"rules-without-controller": {c("kubectl apply -f shop-ingress.yaml")},
			"install-controller":       {c("kubectl apply -f ingress-nginx.yaml")},
		},
		"host-and-path-routing": {
			"path-routing": {{file: "shop-ingress.yaml", contents: shopIngressWithAPI}},
			"host-routing": {c(`kubectl create ingress blog --class=nginx --rule="blog.example.com/*=blog:80"`)},
		},
		"tls-and-gateway-api": {
			"create-tls-secret": {c("kubectl create secret tls shop-tls --cert=tls.crt --key=tls.key")},
			"enable-tls":        {{file: "shop-ingress.yaml", contents: shopIngressTLS}},
		},
	} {
		exerciseSolutions[k] = v
	}
	for k, v := range map[string][]step{
		"two-sites": {
			c("kubectl expose deployment store --port=80 --target-port=3000"),
			c("kubectl expose deployment blog --port=80"),
			c(`kubectl create ingress public --class=nginx --rule="store.example.com/*=store:80" --rule="blog.example.com/*=blog:80"`),
		},
		"fix-broken-ingress": {{file: "shop-ingress.yaml", contents: shopIngressWithAPI}},
	} {
		challengeSolutions[k] = v
	}
}
