from reportlab.pdfgen import canvas
from reportlab.pdfbase import pdfmetrics
from reportlab.pdfbase.cidfonts import UnicodeCIDFont
from pathlib import Path
import sys
from pypdf import PdfReader, PdfWriter
p=Path(sys.argv[1]); p.mkdir(parents=True,exist_ok=True)
pdfmetrics.registerFont(UnicodeCIDFont('STSong-Light'))
c=canvas.Canvas(str(p/'sample.pdf'),pagesize=(595,842),invariant=1)
for n in range(1,9):
 c.bookmarkPage(f'p{n}');c.addOutlineEntry(f'Chapter {n}',f'p{n}',0)
 c.setFillColorRGB(.13,.25,.39);c.rect(40,730,515,65,fill=1,stroke=0)
 c.setFillColorRGB(1,1,1);c.setFont('Helvetica',24);c.drawString(60,755,f'Field notes / {n:02d}')
 c.setFillColorRGB(.1,.1,.1);c.setFont('Helvetica',14);c.drawString(60,690,'Independent PDF reader acceptance document.')
 c.setFont('STSong-Light',18);c.drawString(60,645,'中文阅读验证：搜索、目录与文字选择。')
 c.setFont('Helvetica',12)
 for i in range(15):c.drawString(60,600-i*28,f'Page {n}, line {i+1}. Searchable evidence and selectable text.')
 c.showPage()
c.save()
(p/'damaged.pdf').write_bytes(b'%PDF-1.7\nThis is not a valid PDF.')

reader=PdfReader(p/'sample.pdf')
writer=PdfWriter()
for n in range(256): writer.add_page(reader.pages[n % 8])
with (p/'long.pdf').open('wb') as f: writer.write(f)
writer=PdfWriter(); writer.append(reader); writer.encrypt('test-password',owner_password='owner-test-password',algorithm='AES-256')
with (p/'encrypted.pdf').open('wb') as f: writer.write(f)

with (p/'oversize.pdf').open('wb') as f:
 f.write(b'%PDF-1.7\n'); f.truncate(129*1024*1024)

# A real JPXDecode image exercises PDF.js's packaged OpenJPEG WASM decoder.
from PIL import Image, ImageDraw
from io import BytesIO
from pypdf.generic import NameObject, NumberObject, DictionaryObject, DecodedStreamObject
image=Image.new('RGB',(400,300),(35,65,95))
draw=ImageDraw.Draw(image); draw.rectangle((50,50,350,250),fill=(210,70,90))
buf=BytesIO(); image.save(buf,format='JPEG2000')
writer=PdfWriter(); page=writer.add_blank_page(595,842)
obj=DecodedStreamObject(); obj.set_data(buf.getvalue())
obj.update({NameObject('/Type'):NameObject('/XObject'),NameObject('/Subtype'):NameObject('/Image'),NameObject('/Width'):NumberObject(400),NameObject('/Height'):NumberObject(300),NameObject('/ColorSpace'):NameObject('/DeviceRGB'),NameObject('/BitsPerComponent'):NumberObject(8),NameObject('/Filter'):NameObject('/JPXDecode')})
ref=writer._add_object(obj)
page[NameObject('/Resources')]=DictionaryObject({NameObject('/XObject'):DictionaryObject({NameObject('/Im0'):ref})})
content=DecodedStreamObject(); content.set_data(b'q 500 0 0 375 45 230 cm /Im0 Do Q')
page[NameObject('/Contents')]=writer._add_object(content)
with (p/'jpx.pdf').open('wb') as f: writer.write(f)
