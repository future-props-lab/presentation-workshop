import { useState } from "react";
import { createRoot } from "react-dom/client";
import { SlideCanvas } from "../src/features/presentation-workshop/SlideCanvas";
import {
  newElement,
  newSlide,
} from "../src/features/presentation-workshop/templates";
import "../src/features/presentation-workshop/presentation-canvas.css";

function CanvasFixture() {
  const [slide, setSlide] = useState(() => ({
    ...newSlide(),
    elements: [
      newElement("rect", {
        id: "item",
        x: 150,
        y: 120,
        width: 100,
        height: 80,
      }),
    ],
  }));
  const [selected, select] = useState(["item"]);
  const [commits, setCommits] = useState(0);
  const [boxSelect, setBoxSelect] = useState(false);
  const { x, y } = slide.elements[0];
  return (
    <>
      <button onClick={() => setBoxSelect(true)}>框选</button>
      <output data-testid="committed">{[commits, x, y].join(",")}</output>
      <output data-testid="selection">{selected.join(",")}</output>
      <SlideCanvas
        slide={slide}
        selected={selected}
        select={select}
        boxSelect={boxSelect}
        onBoxSelectEnd={() => setBoxSelect(false)}
        replace={(next) => {
          setSlide(next);
          setCommits((count) => count + 1);
        }}
        editing={null}
        setEditing={() => {}}
        onText={() => {}}
        onReady={() => {}}
        onComposition={() => {}}
        readOnly={false}
        zoom={1}
      />
    </>
  );
}

createRoot(document.getElementById("canvas-test")!).render(<CanvasFixture />);
