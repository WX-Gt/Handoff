"""Issue short-lived certificates into a new, private deployment directory."""
import datetime as dt
import ipaddress
from pathlib import Path
import sys
from cryptography import x509
from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric import ec
from cryptography.x509.oid import NameOID, ExtendedKeyUsageOID as Usage

root = Path(sys.argv[1])
server_ip = ipaddress.ip_address(sys.argv[2])
root.mkdir(mode=0o700, exist_ok=False)
now = dt.datetime.now(dt.timezone.utc)
issuer = x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, "Handoff practice CA")])
ca_key = ec.generate_private_key(ec.SECP256R1())


def certificate(name, key):
    return (x509.CertificateBuilder().issuer_name(issuer).subject_name(name)
            .public_key(key.public_key()).serial_number(x509.random_serial_number())
            .not_valid_before(now - dt.timedelta(hours=1))
            .not_valid_after(now + dt.timedelta(days=90)))


ca = (certificate(issuer, ca_key).add_extension(x509.BasicConstraints(ca=True, path_length=0), True)
      .sign(ca_key, hashes.SHA256()))
pem = serialization.Encoding.PEM
for role in ["server", "lead", "member"]:
    folder = root / role
    folder.mkdir(mode=0o700)
    key = ec.generate_private_key(ec.SECP256R1())
    name = x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, role)])
    cert = certificate(name, key)
    if role == "server":
        cert = cert.add_extension(x509.SubjectAlternativeName([x509.IPAddress(server_ip)]), False)
    purpose = Usage.SERVER_AUTH if role == "server" else Usage.CLIENT_AUTH
    cert = cert.add_extension(x509.ExtendedKeyUsage([purpose]), True).sign(ca_key, hashes.SHA256())
    stem = "server" if role == "server" else "client"
    (folder / "ca.pem").write_bytes(ca.public_bytes(pem))
    (folder / (stem + ".pem")).write_bytes(cert.public_bytes(pem))
    (folder / (stem + ".key")).write_bytes(key.private_bytes(
        pem, serialization.PrivateFormat.PKCS8, serialization.NoEncryption()))
print("Expires", ca.not_valid_after_utc.isoformat())
