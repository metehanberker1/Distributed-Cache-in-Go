const grpc = require('@grpc/grpc-js');
const protoLoader = require('@grpc/proto-loader');
const path = require('path');

function loadClient(addr) {
  const protoPath = path.join(__dirname, '..', '..', 'api', 'proto', 'flashcache.proto');
  const pkgDef = protoLoader.loadSync(protoPath, { keepCase: true, longs: String, enums: String, defaults: true, oneofs: true });
  const proto = grpc.loadPackageDefinition(pkgDef).flashcache.v1;
  const creds = process.env.GRPC_TLS === '1' ? grpc.credentials.createSsl() : grpc.credentials.createInsecure();
  return new proto.FlashCache(addr, creds);
}

class Client {
  constructor(addresses) {
    if (!addresses || !addresses.length) throw new Error('addresses required');
    this.addresses = addresses;
    this.rr = 0;
  }
  nextAddr() { const a = this.addresses[this.rr % this.addresses.length]; this.rr++; return a; }
  set(key, value, ttlSeconds = 0) {
    return new Promise((resolve, reject) => {
      const cli = loadClient(this.nextAddr());
      cli.Set({ key, value, ttl_seconds: ttlSeconds }, (err, _resp) => err ? reject(err) : resolve());
    });
  }
  get(key) {
    return new Promise((resolve, reject) => {
      const cli = loadClient(this.nextAddr());
      cli.Get({ key }, (err, resp) => err ? reject(err) : resolve(resp));
    });
  }
}

module.exports = { Client };
