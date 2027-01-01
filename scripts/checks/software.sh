everyday=$(
  cat <<'COMMANDS'
try() {
  local name=$1 printed
  shift
  if printed=$("$@" 2>&1); then echo "$name works"; else echo "$name failed: $printed"; fi
}
work=$(mktemp -d) && cd "$work" && echo plum > jam.txt
try pip pip --version
try node node --eval 1
try npm npm --version
try git git --version
try curl curl --version
try wget wget --version
try jq jq --null-input 1
try ripgrep rg plum jam.txt
try sqlite sqlite3 jam.db "select 1"
try zip zip --quiet jam.zip jam.txt
try unzip unzip -p jam.zip
try 7-zip 7z a -bso0 jam.7z jam.txt
try python python3 -c '
import bs4, docx, lxml.etree, numpy, openpyxl, pandas, PIL, pypdf, requests, yaml
from matplotlib import pyplot
from reportlab.pdfgen import canvas
pyplot.plot([1, 2])
pyplot.savefig("jam.png")
page = canvas.Canvas("jam.pdf")
page.drawString(99, 700, "plum")
page.save()
pandas.DataFrame({"jam": ["plum"]}).to_excel("jam.xlsx")
'
try poppler sh -c 'pdftotext jam.pdf - | grep plum'
try qpdf qpdf --check jam.pdf
try imagemagick magick jam.png -resize 50% small.png
COMMANDS
)

same "a chat's own user can use every everyday tool, with no internet" \
  "$(printf '%s works\n' pip node npm git curl wget jq ripgrep sqlite zip unzip 7-zip python poppler qpdf imagemagick)"$'\n{"exit_code":0}' \
  "$(as_job 1 "$everyday")"
