"""Local helpers. JSON on stdin/stdout, UTF-8. Images and credentials stay out of argv."""
import base64
import io
import json
import re
import sys
import unicodedata
from functools import cache
from hashlib import sha256


@cache
def ocr_engine():
    from rapidocr import RapidOCR
    model=RapidOCR(params={"Global.log_level":"error","Global.use_cls":False,
                           "EngineConfig.onnxruntime.intra_op_num_threads":2,
                           "EngineConfig.onnxruntime.inter_op_num_threads":1})
    def detect(data):
        result=model(data,use_det=True,use_cls=False,use_rec=True)
        return list(zip(result.boxes,result.txts,result.scores)) if result.txts else [],None
    def read_line(data):
        result=model(data,use_det=False,use_cls=False,use_rec=True)
        return list(zip(result.txts,result.scores)) if result.txts else []
    detect.read_line=read_line
    return detect

def read_inventory_value(panel, engine, y, height):
    from PIL import ImageOps
    import numpy as np
    band=panel.crop((round(.71*panel.width),round(y-.8*height),
                     round(.985*panel.width),round(y+.8*height))).convert("L")
    bounds=band.point(lambda pixel: 255 if pixel>165 else 0).getbbox()
    if not bounds: return None
    glyph=ImageOps.expand(band.crop(bounds),border=5,fill=0)
    readings=[]
    for scale in (2,3):
        line=engine.read_line(np.asarray(glyph.resize((glyph.width*scale,glyph.height*scale)).convert("RGB")))
        if len(line)!=1: return None
        text,confidence=line[0]
        value=unicodedata.normalize("NFKC",text).strip()
        if confidence<.98 or not re.fullmatch(r"\d+(?:\.\d+)?%?",value): return None
        readings.append((value,confidence))
    if readings[0][0]==readings[1][0]:
        return readings[0][0], min(score for _,score in readings)
    return None


def inventory_text_panel(panel):
    """OCR input for the 16:9 replacement screen, in the game's native pixels."""
    import cv2
    import numpy as np
    w,h=panel.size
    if w<220 or abs(w/h-.488)>.014:
        return None
    rgb=np.asarray(panel)
    brightness=rgb.max(axis=2)
    text=np.zeros((round(.60*h),w),np.uint8)
    def label(left,top,right,bottom,threshold):
        x,y,r,b=round(left*w),round(top*h),round(right*w),round(bottom*h)
        text[y:b,x:r]=(brightness[y:b,x:r]>threshold)*255
    def heading(top,bottom):
        # Only the solid gray glyphs are stable over the animated backdrop.
        x,r,y,b=round(.037*w),round(.24*w),round(top*h),round(bottom*h)
        crop=rgb[y:b,x:r]
        gray=crop[:,:,0]
        ink=(gray==crop[:,:,1])&(gray==crop[:,:,2])&(gray>=100)&(gray<=180)
        counts=np.bincount(gray[ink],minlength=256)
        if counts.max()<gray.size*.03: return False
        solid=((gray==counts.argmax())&ink).astype(np.uint8)*255
        text[y:b,x:r]=cv2.dilate(solid,np.ones((1,max(1,round(h/535))),np.uint8))
        return True
    label(.035,.008,.98,.081,249)  # Name and slot
    label(.16,.083,.79,.15,170)  # Current and maximum level determine rarity
    if not heading(.157,.201) or not heading(.28,.324): return None
    label(.076,.21,.955,.265,150)
    for top in (.327,.392,.457,.522):
        label(.076,top,.955,top+.055,150)
    return text

def inventory_text_key(text):
    if text is None: return ""
    digest=sha256(str(text.shape).encode("ascii"))
    digest.update(text)
    return digest.hexdigest()

def captured_detail(image_id):
    if _last_detail is None or _last_detail[0]!=image_id:
        raise ValueError("当前盘面截图已变化，请重新读取")
    return _last_detail[1]

def wearer_badge(panel,bounds):
    import numpy as np
    x,y,r,b=bounds
    if not (0<=x<r<=panel.width and 0<=y<b<=panel.height): return True
    pixels=np.asarray(panel.crop(bounds),dtype=np.int16)
    bright=pixels.max(axis=2)
    return float(((bright>100)|(bright-pixels.min(axis=2)>35)).mean())>.045

def recognize(request, engine=None):
    from PIL import Image
    import numpy as np

    engine = engine or ocr_engine()
    if "captureId" in request:
        data = captured_detail(request["captureId"])
    else:
        data = base64.b64decode(request["data"])
    def parse(pixels, value_reader=None):
        boxes, _ = engine(pixels)
        return parse_boxes(boxes or [], request["stats"], request["sets"], value_reader)
    result = None
    normalized=False
    if request.get("inventoryDetail"):
        # The verified 16:9 replacement panel contains four substat rows above
        # the set description. Keep the original image for review and ownership.
        panel = Image.open(io.BytesIO(data)).convert("RGB")
        text=inventory_text_panel(panel)
        if text is not None:
            result=parse(np.repeat(text[:,:,None],3,axis=2))
            normalized=result.get("disc") is not None and not result.get("reason")
        if not normalized:
            rows = panel.crop((0, 0, panel.width, round(panel.height * .64)))
            result = parse(np.asarray(rows),lambda y,h: read_inventory_value(panel,engine,y,h))
    if result is None or result.get("reason"):
        result = parse(data)
    region = result.pop("badgeRegion", None)
    if result.get("disc") and result["reason"] == "识别置信度偏低，请核对原图":
        # Keep the original when a second scale disagrees even on one displayed roll.
        original=Image.open(io.BytesIO(data)).convert("RGB")
        if original.width*original.height < 2000000:
            larger=original.resize((round(original.width*1.4),round(original.height*1.4)),Image.Resampling.LANCZOS)
            alt,_=engine(np.asarray(larger))
            check=parse_boxes(alt or [],request["stats"],request["sets"])
            if not check["reason"] and check.get("disc")==result["disc"]:
                result["reason"],result["confidence"]="",check["confidence"]
    if result.get("disc"):
        # A portrait is shown beside the level on equipped discs. If that part
        # was cropped or isn't empty, leave the owner unresolved for roster sync.
        unresolved = True
        if region:
            img = Image.open(io.BytesIO(data)).convert("RGB")
            x,y,r = region
            bbox = (int(x-r),int(y-r),int(x+r),int(y+r))
            if bbox[0]>=0 and bbox[1]>=0 and bbox[2]<=img.width and bbox[3]<=img.height:
                unresolved=wearer_badge(img,bbox)
                if normalized:
                    result["badgeBounds"]=bbox
        result["disc"]["unverified"] = unresolved
    return result


def parse_boxes(boxes, definitions, sets, value_reader=None):
    words = []
    for poly, text, score in boxes:
        xs, ys = zip(*poly)
        value = re.sub(r"\s+", "", unicodedata.normalize("NFKC", text))
        words.append((min(xs), (min(ys)+max(ys))/2, max(xs), max(ys)-min(ys), value, float(score)))
    words.sort(key=lambda b: b[1])
    raw = "\n".join(w[4] for w in words)
    result = {"text": raw, "reason": "", "confidence": 0}

    def review(why):
        result["reason"] = why
        return result

    title = re.compile(r"([\u3400-\u9fff·]{2,16})[\[【(]([1-6])[\]】)]?")
    titles = [(b, title.search(b[4])) for b in words if title.search(b[4])]
    # Pair anchors in the same column. Other inventory cards can also display a set and slot.
    sections = []
    for main in (w for w in words if w[4] == "主属性"):
        sub = next((w for w in words if w[4] == "副属性" and w[1] > main[1]
                    and abs(w[0]-main[0]) < main[3]*4), None)
        candidates = [(w,m) for w,m in titles if w[1]<main[1] and abs(w[0]-main[0])<main[3]*6]
        if sub and candidates:
            head, match = candidates[-1]
            sections.append((head, match, main, sub))
    if len(sections) != 1:
        return review("请打开一张驱动盘的详情，或裁剪至单张盘面")
    head, match, main, sub = sections[0]
    name, slot = match.group(1), int(match.group(2))
    if name not in sets:
        # Accept only an unambiguous one-glyph substitution/deletion in a known set.
        def near(known):
            if len(known)==len(name):
                return len(name)>=4 and sum(a!=b for a,b in zip(known,name))==1
            return len(name)>=3 and len(known)==len(name)+1 and any(
                known[:i]+known[i+1:]==name for i in range(len(known)))
        matches=[v for v in sets if near(v)]
        if len(matches)==1:
            name=matches[0]
    level = next((re.search(r"(?:等级|Lv\.?)?(\d{1,2})/(\d{1,2})", w[4], re.I)
                  for w in words if main and head[1] < w[1] < main[1] and "/" in w[4]
                  and re.search(r"(\d{1,2})/(\d{1,2})", w[4])), None)
    if not (main and sub and level):
        return review("未能完整定位等级、主属性和副属性")
    if int(level[1]) != 15:
        return {"status":"skipped","reason":"仅采集 15 级驱动盘","text":"","confidence":0}
    disc = {"set": name, "slot": slot, "level": int(level[1]), "rarity":{"15":"S","12":"A","9":"B"}.get(level[2],""), "main": {}, "sub": {}}
    result["disc"] = disc
    level_box = next(w for w in words if head[1]<w[1]<main[1] and level.group(0) in w[4])
    samples = [head[5], main[5], sub[5]]
    numeric_scores = []
    labels = {s["label"] for s in definitions}
    aliases = {"以太属性伤害加成": "以太伤害加成", "生命值上限": "生命值"}
    all_labels = sorted(labels | set(aliases), key=len, reverse=True)
    numeric = re.compile(r"\d+(?:[.]\d+)?%?")
    end = min((w[1] for w in words if w[4]=="套装效果" and w[1]>sub[1]
               and abs(w[0]-sub[0])<sub[3]*4), default=float("inf"))
    for box in words:
        x, y, right, h, txt, score = box
        if not main[1] < y < end or not (main[0]-h*2 <= x <= main[0]+h*5):
            continue
        label = next((label for label in all_labels if txt.startswith(label)), None)
        if not label:
            continue
        suffix = txt[len(label):]
        roll = re.match(r"^\+(\d)", suffix)
        if roll:
            suffix = suffix[roll.end():]
        if not numeric.fullmatch(suffix):
            nearby = [p for p in words if p[0] > right - h*.15 and abs(p[1]-y) < max(h,p[3])*.6
                      and numeric.fullmatch(p[4])]
            if not nearby:
                recovered = value_reader(y,h) if value_reader and y>sub[1] else None
                if recovered is None:
                    return review(f"未读到{label}的数值")
                suffix, confidence = recovered
            else:
                value_box = min(nearby, key=lambda p: p[0])
                suffix, confidence = value_box[4:6]
                if y < sub[1]:
                    result["badgeRegion"] = (value_box[2]-.3*level_box[3], level_box[1], level_box[3]*.88)
            samples.append(confidence)
            numeric_scores.append(confidence)
        else:
            numeric_scores.append(score)
        label = aliases.get(label, label)
        percent = suffix.endswith("%")
        stat = next((d for d in definitions if d["label"] == label and d["percent"] == percent), None)
        if not stat:
            return review(f"{label}的数值或百分号需要复核")
        value = float(suffix.rstrip("%"))
        value = round(value / 100, 8) if percent else value
        section = disc["main"] if y < sub[1] else disc["sub"]
        if stat["key"] in section:
            return review(f"{label}重复，请核对该行")
        section[stat["key"]] = value
        if section is disc["sub"] and roll:
            disc.setdefault("subUpgrades", {})[stat["key"]] = {"count": int(roll[1])}
        samples.append(score)
        if section is disc["sub"] and level[2] == "15" and stat.get("roll"):
            rolls = value / stat["roll"]
            if abs(round(rolls)-rolls) > .04 or (roll and round(rolls) != int(roll[1])+1):
                return review(f"{label}的强化次数与数值不一致")
    if disc["sub"]:
        disc["subOrder"] = {"game": list(disc["sub"])}
    result["confidence"] = round(min(samples), 4)
    if name not in sets:
        return review("套装尚未收入目录，请核对名称后保存")
    if len(disc["main"]) != 1 or not (1 <= len(disc["sub"]) <= 4):
        return review("词条行数不完整")
    if level[2] == "15":
        rolls = {d["key"]: d.get("roll", 0) for d in definitions}
        count = sum(v / rolls[k] for k,v in disc["sub"].items() if rolls[k])
        minimum = 3 + int(level[1]) // 3
        if len(disc["sub"]) < min(minimum,4) or not (minimum-.04 <= count <= minimum+1.04):
            return review("副词条数量或强化次数与当前等级不符")
    # For a level-15 S disc the numeric roll budget supplies an independent check.
    if min(numeric_scores, default=0)<.88 or result["confidence"] < (.73 if level[1]=="15" else .88):
        return review("识别置信度偏低，请核对原图")
    return result


class GameFrames:
    """A window-scoped WGC stream. Deliver only a fresh frame requested by the caller."""
    def __init__(self):
        from threading import Event
        self.ready, self.requested = Event(), Event()
        self.control = None
        self.hwnd = None
        self.frame = None
        self.closed = False

    def close(self):
        if self.control is not None:
            self.control.stop()
            self.control.wait()
            self.control = None
        self.hwnd = None

    def read(self, hwnd):
        from windows_capture import WindowsCapture
        from PIL import Image
        import cv2
        # Reopening a stationary surface supplies an initial frame even when the
        # compositor has no updates. Never return the pre-click frame.
        for _ in range(2):
            if self.hwnd != hwnd:
                self.close()
            self.ready.clear()
            self.requested.set()
            wait_seconds = 8 if self.control is None else 1
            if self.control is None:
                self.closed = False
                session = WindowsCapture(window_hwnd=hwnd, cursor_capture=False,
                                         draw_border=False, minimum_update_interval=80)

                @session.event
                def on_frame_arrived(frame, control):
                    if self.requested.is_set():
                        self.requested.clear()
                        self.frame = Image.fromarray(cv2.cvtColor(frame.frame_buffer, cv2.COLOR_BGRA2RGB))
                        self.ready.set()

                @session.event
                def on_closed():
                    self.closed = True
                    self.ready.set()

                self.control = session.start_free_threaded()
                self.hwnd = hwnd
            if self.ready.wait(wait_seconds):
                if self.closed:
                    raise ValueError("游戏窗口已关闭")
                return self.frame
            self.close()
        raise ValueError("游戏窗口未返回画面，请还原窗口再试")


_scan_frames = None
_last_detail = None


def game(request, action):
    if sys.platform != "win32":
        raise ValueError("自动窗口采集需要 Windows 游戏主机")
    if action == "action" and request.get("key") in ("discs_next", "discs_previous"):
        page = inventory_page(request.get("mode"), request["key"] == "discs_next")
        return {"posted": page["moved"]}
    import ctypes as ct
    from ctypes import wintypes as wt
    from PIL import ImageStat

    u, k = ct.windll.user32, ct.windll.kernel32
    # DPI-aware client coordinates on mixed-DPI displays.
    try:
        u.SetProcessDpiAwarenessContext(ct.c_void_p(-4))
    except AttributeError:
        u.SetProcessDPIAware()
    for fn in (u.IsWindowVisible,u.IsIconic):
        fn.argtypes=[wt.HWND]
    u.GetWindowThreadProcessId.argtypes=[wt.HWND,ct.POINTER(wt.DWORD)]
    u.GetClientRect.argtypes=[wt.HWND,ct.POINTER(wt.RECT)]
    u.GetWindowRect.argtypes=[wt.HWND,ct.POINTER(wt.RECT)]
    u.ClientToScreen.argtypes=[wt.HWND,ct.POINTER(wt.POINT)]
    u.PostMessageW.argtypes=[wt.HWND,wt.UINT,wt.WPARAM,wt.LPARAM]
    k.OpenProcess.argtypes=[wt.DWORD,wt.BOOL,wt.DWORD]
    k.OpenProcess.restype = wt.HANDLE
    k.QueryFullProcessImageNameW.argtypes = [wt.HANDLE, wt.DWORD, wt.LPWSTR, ct.POINTER(wt.DWORD)]
    k.CloseHandle.argtypes = [wt.HANDLE]
    found = []
    @ct.WINFUNCTYPE(wt.BOOL, wt.HWND, wt.LPARAM)
    def visit(hwnd, _):
        if not u.IsWindowVisible(hwnd):
            return True
        pid = wt.DWORD()
        u.GetWindowThreadProcessId(hwnd, ct.byref(pid))
        handle = k.OpenProcess(0x1000, False, pid.value)
        if handle:
            buf, size = ct.create_unicode_buffer(2048), wt.DWORD(2048)
            try:
                ok = k.QueryFullProcessImageNameW(handle, 0, buf, ct.byref(size))
                if ok and buf.value.rsplit("\\",1)[-1].lower() in {"zenlesszonezero.exe", "绝区零.exe"}:
                    rect = wt.RECT()
                    if u.GetClientRect(hwnd, ct.byref(rect)) and rect.right>200 and rect.bottom>150:
                        found.append((hwnd, rect.right, rect.bottom))
            finally:
                k.CloseHandle(handle)
        return True
    u.EnumWindows(visit, 0)
    if not found:
        if action == "detect":
            return {"running": False}
        raise ValueError("未检测到绝区零游戏窗口")
    hwnd, width, height = max(found, key=lambda v:v[1]*v[2])
    if action == "detect":
        return {"running": True, "width": width, "height": height, "minimized": bool(u.IsIconic(hwnd))}
    if u.IsIconic(hwnd):
        raise ValueError("请还原游戏窗口后再采集")
    if action in ("capture","surface"):
        frames = _scan_frames or GameFrames()
        try:
            frame = frames.read(hwnd)
        finally:
            if frames is not _scan_frames:
                frames.close()
        if frame.size != (width,height):
            rect, point = wt.RECT(), wt.POINT(0,0)
            dwm = ct.windll.dwmapi.DwmGetWindowAttribute
            dwm.argtypes = [wt.HWND, wt.DWORD, ct.c_void_p, wt.DWORD]
            if dwm(hwnd, 9, ct.byref(rect), ct.sizeof(rect)) or not u.ClientToScreen(hwnd,ct.byref(point)):
                raise ValueError("无法确定游戏客户区")
            x,y = point.x-rect.left, point.y-rect.top
            if x < 0 or y < 0 or x+width > frame.width or y+height > frame.height:
                raise ValueError("游戏窗口尺寸已变化，请重新采集")
            frame = frame.crop((x,y,x+width,y+height))
        if max(ImageStat.Stat(frame.resize((80,45))).stddev) < 2:
            raise ValueError("游戏窗口返回空白帧，请尝试窗口化或无边框模式")
        if action=="surface":
            return frame
        buf=io.BytesIO()
        frame.save(buf, format="PNG")
        return {"data":base64.b64encode(buf.getvalue()).decode("ascii")}
    import time
    key=request["key"]
    mode=request.get("mode") or "background"
    if mode not in ("foreground","background"):
        raise ValueError("请选择后台窗口消息或前台游戏输入")
    if mode == "foreground":
        u.GetForegroundWindow.restype=wt.HWND
        u.SetForegroundWindow.argtypes=[wt.HWND]
        if u.GetForegroundWindow()!=hwnd:
            u.SetForegroundWindow(hwnd)
            time.sleep(.12)
        if u.GetForegroundWindow()!=hwnd:
            raise ValueError("游戏未取得焦点，已取消输入")
    if key in ("click", "scroll_list"):
        x,y=request.get("x"),request.get("y")
        if x is None or y is None or not (0 <= x <= 1 and 0 <= y <= 1):
            raise ValueError("点击位置须为 0 到 1 的客户区坐标")
        px,py=round(x*(width-1)),round(y*(height-1))
        if mode=="foreground":
            point=wt.POINT(px,py)
            u.WindowFromPoint.argtypes=[wt.POINT]
            u.WindowFromPoint.restype=wt.HWND
            u.GetAncestor.argtypes=[wt.HWND,wt.UINT]
            u.GetAncestor.restype=wt.HWND
            if not u.ClientToScreen(hwnd,ct.byref(point)) or u.GetAncestor(u.WindowFromPoint(point),2)!=hwnd:
                raise ValueError("点击位置被其他窗口遮挡")
            if not u.SetCursorPos(point.x,point.y) or u.GetForegroundWindow()!=hwnd:
                raise ValueError("游戏未取得焦点，已取消点击")
            if key == "scroll_list":
                u.mouse_event(0x0800,0,0,-360,0)
                return {"posted":True}
            u.mouse_event(2,0,0,0,0)
            time.sleep(.05)
            u.mouse_event(4,0,0,0,0)
            return {"posted":True}
        if key == "scroll_list":
            raise ValueError("套装翻页需要前台窗口输入")
        position=py<<16 | px
        messages=[(0x0200,0,position),(0x0201,1,position),(0x0202,0,position)]
    else:
        vk={"up":38,"down":40,"left":37,"right":39,"enter":13,"escape":27,"inventory":66}.get(key)
        if not vk:
            raise ValueError("仅支持方向键、确认、返回及客户区点击")
        scancode=u.MapVirtualKeyW(vk,0)
        if mode=="foreground":
            u.keybd_event(vk,scancode,0,0)
            time.sleep(.06)
            u.keybd_event(vk,scancode,2,0)
            return {"posted":True}
        scan=scancode<<16 | 1
        messages=[(0x100,vk,scan),(0x101,vk,scan | (3<<30))]
    for message,wparam,lparam in messages:
        if not u.PostMessageW(hwnd,message,wparam,lparam):
            raise ValueError("游戏窗口拒绝输入")
    return {"posted":True}

def inventory_grid(frame):
    """Find the rarity strips on visible disc sleeves and the yellow selection outline."""
    import cv2
    import numpy as np
    w,h=frame.size
    grid_width=int(.315*w)
    hsv=cv2.cvtColor(np.asarray(frame.crop((0,0,grid_width,h))),cv2.COLOR_RGB2HSV)
    hue,sat,val=cv2.split(hsv)
    # The S rarity band is orange; the animated yellow selection ring must not
    # join it and change the count as the selection moves.
    region=((hue>=15)&(hue<=23))|((hue>90)&(hue<164))
    strips=((region&(sat>105)&(val>170)).astype(np.uint8))*255
    strips[:int(.095*h)]=0
    strips[int(.90*h):]=0
    def rects(mask):
        return [cv2.boundingRect(c) for c in cv2.findContours(mask,cv2.RETR_EXTERNAL,cv2.CHAIN_APPROX_SIMPLE)[0]]
    cells=[]
    for x,y,sw,sh in rects(strips):
        if .048*w<sw<.067*w and .006*h<sh<.033*h:
            cells.append((x+sw/2, y+sh-sw*.51))
    selected=[]
    for x,y,rw,rh in rects(cv2.inRange(hsv,(22,95,165),(40,255,255))):
        if x+rw<grid_width and x<.31*w and .05*w<rw<.077*w and .082*h<rh<.133*h:
            selected.append((x+rw/2,y+rh/2))
    for x,y in selected:
        if not any(abs(x-cx)<w*.018 and abs(y-cy)<h*.035 for cx,cy in cells):
            cells.append((x,y))
    rows=[]
    for cell in sorted(cells,key=lambda p:p[1]):
        if not rows or abs(cell[1]-rows[-1][0][1])>h*.035:
            rows.append([])
        rows[-1].append(cell)
    cells=[p for row in rows for p in sorted(row)]
    if not cells or len(cells)>24:
        raise ValueError("请打开游戏内驱动盘列表并关闭筛选弹窗")
    return cells,selected

def ui_words(engine, frame, region, scale=1):
    import numpy as np
    w,h=frame.size
    x,y,r,b=[round(v*n) for v,n in zip(region,(w,h,w,h))]
    crop=frame.crop((x,y,r,b))
    scale=max(scale,round(34/(h*.026)))
    if scale>1:
        crop=crop.resize((crop.width*scale,crop.height*scale))
    boxes,_=engine(np.asarray(crop))
    return [(re.sub(r"\s+","",unicodedata.normalize("NFKC",word)),(x+poly[:,0].mean()/scale)/w,
             (y+poly[:,1].mean()/scale)/h,score) for poly,word,score in boxes]


RING = ((.642,.290),(.591,.496),(.642,.700),(.812,.700),(.868,.496),(.812,.290))

def ring_slot(frame):
    import cv2
    import numpy as np
    w,h=frame.size
    if abs(w/h-16/9)>.035:
        raise ValueError("暂未标定此宽高比的驱动盘替换界面")
    rgb=np.asarray(frame)
    # The level plate cuts through the lower arc. Measure the circumference
    # around each socket instead of assuming the outline is a closed contour.
    angles=np.linspace(0,2*np.pi,100,endpoint=False)[:,None]
    radii=np.linspace(.077,.096,16)*h
    scores=[]
    for cx,cy in RING:
        xs=np.rint(cx*w+radii*np.cos(angles)).astype(int)
        ys=np.rint(cy*h+radii*np.sin(angles)).astype(int)
        hsv=cv2.cvtColor(rgb[ys,xs],cv2.COLOR_RGB2HSV)
        scores.append(cv2.inRange(hsv,(18,100,145),(40,255,255)).any(axis=1).mean())
    best,second=np.argsort(scores)[-2:][::-1]
    if scores[best]>=.55 and scores[best]-scores[second]>=.25:
        return int(best)+1
    raise ValueError("请打开代理人的驱动盘替换界面，露出右侧六个盘位")


def configure_inventory(request):
    import time
    import cv2
    import numpy as np
    engine=ocr_engine()
    def surface(): return game({},"surface")
    def click(x,y):
        game({"key":"click","x":float(x),"y":float(y),"mode":"foreground"},"action")
        time.sleep(.32)
    def words(region): return ui_words(engine,surface(),region)
    def button(label,region):
        hits=[(x,y) for t,x,y,c in words(region) if t==label and c>=.80]
        if len(hits)!=1: raise ValueError("未定位到游戏控件「"+label+"」，采集已停止")
        click(*hits[0])
    def header(region,label):
        if not any(t==label and c>=.78 for t,x,y,c in words(region)):
            raise ValueError("请打开游戏的「"+label+"」界面")

    frame=surface()
    uid=request.get("uid","")
    in_sidebar=any(t=="驱动盘筛选" and c>=.8 for t,_,_,c in ui_words(engine,frame,(.64,.005,.85,.09)))
    if not in_sidebar:
        try:
            if not any(t=="筛选" and c>=.8 for t,_,_,c in ui_words(engine,frame,(.082,.008,.223,.085))):
                raise ValueError("当前未显示驱动盘筛选入口")
            ring_slot(frame)
        except ValueError:
            # All agents share the drive inventory. Enter via the highlighted
            # agent, without changing which agent or equipment the player uses.
            def labels(frame,region):
                return {t:(x,y) for t,x,y,c in ui_words(engine,frame,region) if c>=.82}
            footer=(.028,.84,.95,.998)
            menu=labels(frame,footer)
            if any("快捷轮盘" in label for label in menu):
                game({"key":"escape","mode":"foreground"},"action")
                time.sleep(.85)
                frame=surface()
                menu=labels(frame,footer)
            if {"代理人","仓库","设置"}<=menu.keys():
                x,y=menu["代理人"]
                click(x,y-.052)
                time.sleep(.65)
                frame=surface()
            agent_tabs=labels(frame,(.50,.69,.69,.944))
            if {"装备","基础","技能"}<=agent_tabs.keys():
                click(*agent_tabs["装备"])
                time.sleep(.68)
                frame=surface()
            equipment=labels(frame,(.525,.86,.944,.966))
            if not {"装备","基础","技能"}<=equipment.keys():
                raise ValueError("请打开游戏主菜单、代理人装备或驱动盘替换界面")
            click(*RING[0])
            time.sleep(.62)
            ring_slot(surface())
    if uid:
        tokens=ui_words(engine,surface(),(.9315,.961,1,1),3)
        if not any(re.fullmatch(r"UID[:：]?"+re.escape(uid),t,re.I) and c>=.84 for t,_,_,c in tokens):
            raise ValueError("当前游戏窗口 UID 与库存档案未能核对")
    if not in_sidebar:
        button("筛选",(.082,.008,.223,.085))
    header((.64,.005,.85,.09),"驱动盘筛选")
    # Reset all previous status, main/substat and rarity restrictions.
    button("重置",(.68,.912,.817,.996))
    button("点击选择",(.67,.19,.96,.38))
    header((.196,.146,.38,.247),"套装筛选")
    wanted=set(request["sets"])
    remaining=wanted.copy()
    previous=None
    for page in range(16):
        cards=words((.425,.332,.778,.765))
        names={word:(x,y) for word,x,y,c in cards if word in remaining and c>=.84}
        for name,(x,y) in names.items():
            click(x,y-.035)
            remaining.remove(name)
        if not remaining: break
        signature=tuple((t,round(y,2)) for t,x,y,c in cards if re.search(r"[\u3400-\u9fff]{2}",t))
        if page and signature==previous: break
        previous=signature
        game({"key":"scroll_list","mode":"foreground","x":.66,"y":.61},"action")
        time.sleep(.55)
    if remaining:
        raise ValueError("未在套装选择中确认："+ "、".join(sorted(remaining)))
    button("确认筛选",(.506,.77,.696,.84))
    # The transition briefly displays the old sidebar. Each selected set then
    # occupies one blue chip; read its center label independently of the count.
    selected=set()
    for _ in range(5):
        frame=surface()
        w,h=frame.size
        hsv=cv2.cvtColor(np.asarray(frame),cv2.COLOR_RGB2HSV)
        mask=cv2.inRange(hsv,(91,145,140),(116,255,255))
        chips=[]
        for c in cv2.findContours(mask,cv2.RETR_EXTERNAL,cv2.CHAIN_APPROX_SIMPLE)[0]:
            x,y,cw,ch=cv2.boundingRect(c)
            if .66*w<x<.71*w and .20*h<y<.86*h and .24*w<cw<.32*w and .022*h<ch<.07*h:
                chips.append((x,y,cw,ch))
        selected=set()
        if len(chips)==len(wanted):
            for x,y,cw,ch in chips:
                lines=ui_words(engine,frame,((x+.12*cw)/w,(y-.12*ch)/h,(x+.88*cw)/w,(y+1.12*ch)/h),2)
                for t,_,_,conf in lines:
                    for name in wanted:
                        if conf>=.76 and re.match(re.escape(name)+r"(?:$|[^\u3400-\u9fff])",t): selected.add(name)
            if selected==wanted: break
        time.sleep(.36)
    else:
        raise ValueError("未能核对已选套装："+ "、".join(sorted(wanted-selected)))
    # The red X closes only the verified filter sidebar.
    header((.64,.005,.85,.09),"驱动盘筛选")
    click(.942,.047)
    ring_slot(surface())
    return {"verified": True}


def select_inventory_slot(request):
    import time
    slot=request["slot"]
    if slot not in range(1,7): raise ValueError("槽位无效")
    def active(expected=None):
        for delay in (0,.16,.25,.4,.55):
            time.sleep(delay)
            try:
                n=ring_slot(game({},"surface"))
                if expected is None or n==expected: return n
            except ValueError:
                pass
        raise ValueError("未能确认装备圆环上的选中槽位")
    if active()!=slot:
        x,y=RING[slot-1]
        game({"key":"click","mode":"foreground","x":x,"y":y},"action")
        time.sleep(.48)
    active(slot)
    # A saved UI scroll can survive selecting the same slot in consecutive runs.
    for _ in range(64):
        if not inventory_page("foreground",False)["moved"]: return {"slot":slot}
    raise ValueError("未能回到当前槽位的第一页")


def sleeve_label(frame,cell):
    w,h=frame.size
    x,y=cell
    return frame.crop((int(x-.030*w),int(y+.057*h),int(x+.030*w),int(y+.088*h)))

def label_stamp(label):
    import numpy as np
    # Ignore cursor highlights and background color around the label.
    return sha256((np.asarray(label.convert("L"))>165).tobytes()).hexdigest()[:24]

# Only reuse labels whose complete crop is pixel-identical. A changed level,
# unreadable crop or different layout still goes through the normal OCR checks.
_level_by_image = {}

def sleeve_levels(frame,cells):
    labels=[sleeve_label(frame,p) for p in cells]
    keys=[(label.size,sha256(label.tobytes()).digest()) for label in labels]
    missing={key:label for key,label in zip(keys,labels) if key not in _level_by_image}
    result={key:_level_by_image[key] for key in keys if key in _level_by_image}
    if missing:
        levels=read_sleeve_labels(list(missing.values()))
        if len(_level_by_image)+len(missing)>512:
            _level_by_image.clear()
        for key,level in zip(missing,levels):
            result[key]=level
            if level>=0:
                _level_by_image[key]=level
    return [result[key] for key in keys]

def read_sleeve_labels(labels):
    from PIL import Image,ImageOps
    import numpy as np
    engine=ocr_engine()
    tile_w,tile_h=230,54
    sheet=Image.new("RGB",(tile_w*2,tile_h*((len(labels)+1)//2)))
    for i,crop in enumerate(labels):
        sheet.paste(crop.resize((tile_w-12,tile_h-8)),((i%2)*tile_w+6,(i//2)*tile_h+4))
    boxes,_=engine(np.asarray(sheet))
    hits={}
    for poly,text,score in boxes:
        match=re.fullmatch(r"等[级級]([0-9]{1,2})",re.sub(r"\s+","",text))
        if match and score>=.98 and 0<=int(match[1])<=15:
            index=int(poly[:,1].mean()//tile_h)*2 + int(poly[:,0].mean()//tile_w)
            hits.setdefault(index,[]).append(int(match[1]))
    levels=[hits[i][0] if len(hits.get(i,[]))==1 else -1 for i in range(len(labels))]
    for i,level in enumerate(levels):
        if level>=0: continue
        original=ImageOps.autocontrast(labels[i].convert("L"))
        for size in ((240,64),(320,88)):
            words=engine.read_line(np.asarray(original.resize(size).convert("RGB")))
            matches=[re.fullmatch(r"等[级級]([0-9]{1,2})",re.sub(r"\s+","",text)) for text,conf in words if conf>=.97]
            values=[int(m[1]) for m in matches if m and int(m[1])<=15]
            if len(values)==1:
                levels[i]=values[0]
                break
    return levels


def pinned_outside_scope(frame, scope):
    # The replacement screen pins the current agent's equipped disc above the
    # filtered results. Its action reads 卸下 instead of 替换. Never click it.
    engine=ocr_engine()
    def labels(region):
        return [t for t,_,_,conf in ui_words(engine,frame,region) if conf>=.88]
    titles=[m for t in labels((.311,.102,.508,.165))
            if (m:=re.fullmatch(r"([\u3400-\u9fff·]{2,16})[\[【(]([1-6])[\]】)]",t))]
    if len(titles)!=1:
        return False
    name,slot=titles[0].groups()
    return (int(slot)==scope["slot"] and name not in scope["sets"]
            and "卸下" in labels((.713,.918,.836,.986))
            and name in labels((.311,.54,.509,.651)))


def inventory_cell(request):
    global _last_detail
    import time
    frame=game({},"surface")
    # Only the replacement screen has both this grid and a selected equipment socket.
    # The dismantling screen reuses the same sleeves for a different operation.
    active_slot=ring_slot(frame)
    if request.get("slot") and active_slot!=request["slot"]:
        raise ValueError("当前游戏槽位与采集范围不同")
    cells,selected=inventory_grid(frame)
    index=request.get("index",0)
    if index<0:
        raise ValueError("盘位序号无效")
    result={"count":len(cells)}
    if index==0 and request.get("levels"):
        result["levels"]=sleeve_levels(frame,cells)
        result["stamps"]=[label_stamp(sleeve_label(frame,p)) for p in cells]
    if index==0 or index>len(cells) or request.get("expectedCount",len(cells))!=len(cells):
        return result
    x,y=cells[index-1]; w,h=frame.size
    expected=request.get("labelStamp")
    if not expected or expected!=label_stamp(sleeve_label(frame,(x,y))):
        if sleeve_levels(frame,[(x,y)])!=[15]:
            raise ValueError("点击前无法确认当前卡片为 15 级，已停止")
    def is_selected(points):
        return any(abs(x-px)<w*.018 and abs(y-py)<h*.035 for px,py in points)
    if not is_selected(selected):
        game({"key":"click","x":x/w,"y":y/h,"mode":request.get("mode")},"action")
        for delay in (.24,.35,.5):
            time.sleep(delay)
            frame=game({},"surface")
            if frame.size!=(w,h):
                raise ValueError("游戏窗口大小已改变，请重新开始本页采集")
            _,selected=inventory_grid(frame)
            if is_selected(selected):
                if ring_slot(frame)!=active_slot:
                    raise ValueError("选盘后游戏槽位已变化")
                break
        else:
            raise ValueError("游戏没有选中目标盘，请确认游戏焦点或使用前台输入")
    if index==1 and request.get("pinnedScope") and pinned_outside_scope(frame,request["pinnedScope"]):
        result["pinnedOutside"]=True
        return result
    # The detail column is independent of the animated agent and equipment preview.
    detail=frame.crop((round(.309*w),round(.097*h),round(.513*w),round(.84*h)))
    buf=io.BytesIO()
    detail.save(buf,format="PNG")
    data=buf.getvalue()
    if _scan_frames is not None:
        _last_detail=(sha256(data).hexdigest(),data)
        result["readingKey"]=inventory_text_key(inventory_text_panel(detail))
    result["data"]=base64.b64encode(data).decode("ascii")
    return result


def inventory_page(mode, forward):
    """Page the visible equipment grid by its own scrollbar, retaining an overlapping row."""
    import itertools
    import time
    import numpy as np

    def layout():
        frame = game({}, "surface")
        cells, _ = inventory_grid(frame)
        # Coordinates refer to the game's UI layout, independent of client resolution.
        strip = np.asarray(frame.resize((1120, 630)))[78:551, 32:34].mean(axis=(1, 2))
        segments = [list(g) for bright, g in itertools.groupby(range(len(strip)), lambda y: strip[y] > 70) if bright]
        thumb = max(segments, key=len, default=[])
        if len(thumb) < 12:
            raise ValueError("无法定位驱动盘列表滚动条")
        rows = []
        for x, y in cells:
            if not rows or abs(y - rows[-1][0]) > .035 * frame.height:
                rows.append([y, 0])
            rows[-1][1] += 1
        return thumb[0] + 78, thumb[-1] + 78, rows, len(cells)

    top, bottom, rows, count = layout()
    if (forward and bottom >= 542) or (not forward and top <= 87):
        return {"moved": False, "count": count}
    position = bottom + 6 if forward else top - 6
    game({"key": "click", "mode": mode, "x": 32.5 / 1120, "y": position / 630}, "action")
    time.sleep(1.3)
    for _ in range(4):
        next_top, next_bottom, _, new_count = layout()
        if (next_top > top if forward else next_top < top):
            break
        time.sleep(.2)
    else:
        raise ValueError("列表未翻页，请核对游戏焦点或选择前台输入")
    if abs((next_bottom - next_top) - (bottom - top)) > 2:
        raise ValueError("翻页时筛选列表发生变化")
    moved_rows = round(len(rows) * abs(next_top - top) / (bottom - top + 1))
    if not 1 <= moved_rows < len(rows):
        raise ValueError("无法确认两页重叠的盘位")
    return {"moved": True, "advance": moved_rows * max(row[1] for row in rows), "count": new_count}

def dispatch(op, args):
    try:
        if op=="inventory_badge":
            from PIL import Image
            panel=Image.open(io.BytesIO(captured_detail(args["captureId"]))).convert("RGB")
            return {"unverified":wearer_badge(panel,args["bounds"])}
        if op=="ocr":
            return recognize(args)
        if op=="inventory_cell":
            return inventory_cell(args)
        if op=="inventory_filter":
            return configure_inventory(args)
        if op=="inventory_slot":
            return select_inventory_slot(args)
        if op=="inventory_page":
            return inventory_page(args.get("mode"), True)
        return game(args,op)
    except Exception as exc:
        return {"error":str(exc) if isinstance(exc,(ValueError,ImportError)) else type(exc).__name__}


if __name__ == "__main__":
    if sys.argv[1] == "batch":
        import cv2
        cv2.setNumThreads(2)
        _scan_frames = GameFrames()
        try:
            for line in sys.stdin:
                req=json.loads(line)
                print(json.dumps(dispatch(req["op"],req["args"]),ensure_ascii=False),flush=True)
        finally:
            _scan_frames.close()
    else:
        print(json.dumps(dispatch(sys.argv[1],json.load(sys.stdin)),ensure_ascii=False))
