[![](images/logo.png)](https://bloxroute.com)
<p align="center">
  <a href="https://github.com/bloXroute-Labs/gateway/blob/master/LICENSE.md">
    <img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="bxgateway is released under the MIT license." />
  </a>
  <a href="https://github.com/bloXroute-Labs/gateway/blob/master/CONTRIBUTING.md">
    <img src="https://img.shields.io/badge/PRs-welcome-brightgreen.svg" alt="PRs welcome!" />
  </a>
  <a href="https://discord.gg/FAYTEMm">
    <img alt="Discord" src="https://img.shields.io/discord/638409433860407300?logo=discord">
  </a>
  <a href="https://twitter.com/intent/follow?screen_name=bloxroutelabs">
    <img alt="Twitter Follow" src="https://img.shields.io/twitter/follow/bloxroutelabs?style=social">
  </a>
</p>

# bloXroute Gateway
The bloXroute Gateway is a blockchain client that attaches to blockchain nodes and acts as an entrypoint to bloXroute's BDN.

## What is bloXroute?
bloXroute is a blockchain scalability solution that allows all cryptocurrencies and blockchains to scale to
thousands of transactions per second (TPS) on-chain, without any protocol changes.

bloXroute solves the scalability bottleneck by addressing the substantial time required for all nodes to synchronize
when handling large volumes of TPS. Most importantly, bloXroute does this in a provably neutral way.

For more information, you can read our [white paper].

## Quick start

You can choose either to either run locally or [Docker] (recommended). Refer to
[our technical documentation][install] for full usage instructions.

## Building the source

Building gateway requires a Go (version 1.25 or later). Once the Go environment is set up, you can build the gateway by running:

```bash
make gateway
```

## Self-hosted feed access

Self-hosted gateways serve feeds using the registered gateway account, without
an account authorization header.
The WebSocket listener binds to all interfaces by default; gRPC defaults to
`127.0.0.1`. Restrict remote access with your network or proxy configuration.
Public builds use registered-account access regardless of the configured node
type; they do not include internal feed authorization.

The `Status`, `Peers`, `Subscriptions`, `TxStoreSummary`, and `Version` gRPC
methods require a loopback connection and do not use an authorization header.
Run their `bxcli` commands on the gateway host or inside its container. Do not
proxy these methods to untrusted clients. `Status` omits raw startup arguments
because they may contain credentials.


The gateway no longer serves the WebSocket `quota_usage` RPC. This does not
affect paid transaction quota enforcement by the relay.

## Contributing

Please read our [contributing guide] contributing guide


## Documentation

You can find our full technical documentation and architecture [on our website][documentation].

## Troubleshooting

Contact us at [our Discord] for further questions.


[white paper]: https://bloxroute.com/wp-content/uploads/2019/01/whitepaper-V1.1-1.pdf
[Docker]: https://www.docker.com
[install]: https://docs.bloxroute.com/gateway
[documentation]: https://docs.bloxroute.com/
[our Discord]: https://discord.gg/jHgpN8b
[contributing guide]: https://github.com/bloXroute-Labs/gateway/blob/master/CONTRIBUTING.md
