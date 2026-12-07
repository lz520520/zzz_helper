"""Start the extracted release with its default paths and an empty inventory."""

from pathlib import Path
import re
import sys
import tempfile
from zipfile import ZipFile

from seed import HTTP, op, server_in


def check_web_assets(url):
    with HTTP.open(url + "/", timeout=10) as response:
        html = response.read().decode()
    assets = re.findall(r'(?:src|href)="(/assets/[^"]+)"', html)
    assert any(path.endswith(".js") for path in assets), "Missing JavaScript bundle"
    assert any(path.endswith(".css") for path in assets), "Missing stylesheet"
    for asset in assets:
        with HTTP.open(url + asset, timeout=10) as response:
            assert response.status == 200 and len(response.read()) > 100, asset
    return assets


def check_archive(archive):
    with tempfile.TemporaryDirectory() as temporary:
        bundle = Path(temporary)
        with ZipFile(archive) as package:
            package.extractall(bundle)
        assert (bundle / "requirements.txt").is_file(), "Missing Python dependency list"
        with server_in(bundle / "zzz_helper.exe", bundle) as url:
            workspace = op(url, "workspace", {})
            assert not workspace["agents"] and not workspace["discs"], "Expected empty inventory"
            assert workspace["sets"] and workspace["engineRules"], "Missing built-in catalog"
            check_web_assets(url)
        assert (bundle / "db" / "cache.db").is_file(), "Default inventory database was not created"


if __name__ == "__main__":
    check_archive(sys.argv[1])
    print("Release verified: application, web assets, SQLite inventory and embedded catalog.")
