package diagram

import (
	"math"
	"slices"
)

const (
	itemGap      = 50
	layerGap     = 80
	labelMargin  = 60 // room beside an edge label for the arrow itself
	orderSweeps  = 8
	alignSweeps  = 12
	bendWidth    = 20
	looseRowSize = 4 // more unconnected boxes than this wrap into rows
)

type link struct{ from, to, edge int }

type layerOptions struct {
	horizontal, flipped bool
	labelRoom           float64
}

type layerResult struct {
	boxes []Bounds
	size  Bounds
	bends map[int][]Point // by edge
}

// vertex is a box, or a bend point standing in for a long edge in a layer it
// crosses.
type vertex struct {
	layer     int
	u         float64 // center across the flow
	breadth   float64 // size across the flow
	depth     float64 // size along the flow
	up, down  []int
	edge, box int // -1 when not applicable
}

// layered is a Sugiyama-style layout: break cycles, assign layers by longest
// path, order each layer to reduce crossings, then align boxes with their
// neighbors.
func layered(sizes []Bounds, links []link, o layerOptions) layerResult {
	res := layerResult{boxes: slices.Clone(sizes), bends: map[int][]Point{}}
	if len(sizes) == 0 {
		return res
	}
	vs := make([]vertex, len(sizes))
	for i, s := range sizes {
		vs[i] = vertex{breadth: s.Width, depth: s.Height, edge: -1, box: i}
		if o.horizontal {
			vs[i].breadth, vs[i].depth = s.Height, s.Width
		}
	}
	forward := acyclic(len(sizes), links)
	assignLayers(vs, forward)
	for _, l := range forward {
		vs = connectLayers(vs, l)
	}
	layers := orderLayers(vs)
	alignLayers(vs, layers)

	gap := max(layerGap, o.labelRoom+labelMargin)
	at := 0.0
	centers := make([]float64, len(layers))
	for i, layer := range layers {
		depth := 0.0
		for _, v := range layer {
			depth = max(depth, vs[v].depth)
		}
		centers[i] = at + depth/2
		at += depth + gap
	}
	total := at - gap
	left, right := math.Inf(1), math.Inf(-1)
	for _, v := range vs {
		left, right = min(left, v.u-v.breadth/2), max(right, v.u+v.breadth/2)
	}
	position := func(v vertex) Point {
		along := centers[v.layer]
		if o.flipped {
			along = total - along
		}
		if o.horizontal {
			return Point{X: along, Y: v.u - left}
		}

		return Point{X: v.u - left, Y: along}
	}
	for _, v := range vs {
		c := position(v)
		if v.box < 0 {
			res.bends[v.edge] = append(res.bends[v.edge], c)

			continue
		}
		b := &res.boxes[v.box]
		b.X, b.Y = c.X-b.Width/2, c.Y-b.Height/2
	}
	res.size = Bounds{Width: right - left, Height: total}
	if o.horizontal {
		res.size.Width, res.size.Height = res.size.Height, res.size.Width
	}

	return res
}

// acyclic returns the links with every back edge of a depth-first walk
// reversed. Starting at sources keeps the natural reading order.
func acyclic(n int, links []link) []link {
	out := make([][]int, n)
	indegree := make([]int, n)
	for i, l := range links {
		out[l.from] = append(out[l.from], i)
		indegree[l.to]++
	}
	res := slices.Clone(links)
	state := make([]int, n) // 0 new, 1 on the path, 2 done
	var visit func(v int)
	visit = func(v int) {
		state[v] = 1
		for _, i := range out[v] {
			switch to := links[i].to; state[to] {
			case 0:
				visit(to)
			case 1:
				res[i].from, res[i].to = to, v
			}
		}
		state[v] = 2
	}
	for pass := range 2 {
		for v := range n {
			if state[v] == 0 && (pass == 1 || indegree[v] == 0) {
				visit(v)
			}
		}
	}

	return res
}

func assignLayers(vs []vertex, links []link) {
	if len(links) == 0 {
		if len(vs) > looseRowSize {
			cols := int(math.Ceil(math.Sqrt(float64(len(vs)))))
			for i := range vs {
				vs[i].layer = i / cols
			}
		}

		return
	}
	indegree := make([]int, len(vs))
	out := make([][]int, len(vs))
	for _, l := range links {
		out[l.from] = append(out[l.from], l.to)
		indegree[l.to]++
	}
	var queue []int
	for v, d := range indegree {
		if d == 0 {
			queue = append(queue, v)
		}
	}
	for len(queue) > 0 {
		v := queue[0]
		queue = queue[1:]
		for _, to := range out[v] {
			vs[to].layer = max(vs[to].layer, vs[v].layer+1)
			if indegree[to]--; indegree[to] == 0 {
				queue = append(queue, to)
			}
		}
	}
}

// connectLayers links two boxes, adding one bend vertex per layer in between.
func connectLayers(vs []vertex, l link) []vertex {
	prev := l.from
	join := func(a, b int) {
		vs[a].down = append(vs[a].down, b)
		vs[b].up = append(vs[b].up, a)
	}
	for layer := vs[l.from].layer + 1; layer < vs[l.to].layer; layer++ {
		vs = append(vs, vertex{layer: layer, breadth: bendWidth, edge: l.edge, box: -1})
		join(prev, len(vs)-1)
		prev = len(vs) - 1
	}
	join(prev, l.to)

	return vs
}

// orderLayers sweeps down and up, sorting each layer by the mean position of
// its neighbors, and keeps the order with the fewest crossings.
func orderLayers(vs []vertex) [][]int {
	depth := 0
	for _, v := range vs {
		depth = max(depth, v.layer+1)
	}
	layers := make([][]int, depth)
	for i, v := range vs {
		layers[v.layer] = append(layers[v.layer], i)
	}
	pos := make([]float64, len(vs))
	index := func(layer []int) {
		for i, v := range layer {
			pos[v] = float64(i)
		}
	}
	for _, layer := range layers {
		index(layer)
	}
	best, bestCrossings := cloneLayers(layers), crossings(vs, layers, pos)
	for sweep := range orderSweeps {
		if bestCrossings == 0 {
			break
		}
		for k := range layers {
			layer, near := layers[k], func(v int) []int { return vs[v].up }
			if sweep%2 == 1 {
				layer, near = layers[depth-1-k], func(v int) []int { return vs[v].down }
			}
			key := make(map[int]float64, len(layer))
			for _, v := range layer {
				key[v] = mean(near(v), pos, pos[v])
			}
			slices.SortStableFunc(layer, func(a, b int) int { return cmpFloat(key[a], key[b]) })
			index(layer)
		}
		if c := crossings(vs, layers, pos); c < bestCrossings {
			best, bestCrossings = cloneLayers(layers), c
		}
	}

	return best
}

func cloneLayers(layers [][]int) [][]int {
	out := make([][]int, len(layers))
	for i, l := range layers {
		out[i] = slices.Clone(l)
	}

	return out
}

func mean(near []int, value []float64, def float64) float64 {
	if len(near) == 0 {
		return def
	}
	sum := 0.0
	for _, v := range near {
		sum += value[v]
	}

	return sum / float64(len(near))
}

// crossings counts edge crossings between neighboring layers as inversions,
// using a Fenwick tree.
func crossings(vs []vertex, layers [][]int, pos []float64) int {
	total := 0
	for k := 1; k < len(layers); k++ {
		tree := make([]int, len(layers[k])+1)
		added := 0
		for _, v := range layers[k-1] {
			for _, to := range vs[v].down {
				notAfter := 0
				for i := int(pos[to]) + 1; i > 0; i -= i & -i {
					notAfter += tree[i]
				}
				total += added - notAfter
			}
			for _, to := range vs[v].down {
				for i := int(pos[to]) + 1; i < len(tree); i += i & -i {
					tree[i]++
				}
				added++
			}
		}
	}

	return total
}

// alignLayers moves every vertex toward the mean of its neighbors while
// keeping the order and the gaps inside each layer.
func alignLayers(vs []vertex, layers [][]int) {
	u := make([]float64, len(vs))
	for _, layer := range layers {
		want := make([]float64, len(layer))
		settle(vs, layer, want, u)
	}
	for sweep := range alignSweeps {
		for k := range layers {
			layer := layers[k]
			if sweep%2 == 1 {
				layer = layers[len(layers)-1-k]
			}
			want := make([]float64, len(layer))
			for i, v := range layer {
				near := vs[v].up
				if sweep%2 == 1 {
					near = vs[v].down
				}
				// The last sweeps look both ways to balance the picture.
				if sweep >= alignSweeps-2 {
					near = slices.Concat(vs[v].up, vs[v].down)
				}
				want[i] = mean(near, u, u[v])
			}
			settle(vs, layer, want, u)
		}
	}
	for i := range vs {
		vs[i].u = u[i]
	}
}

// settle writes the positions closest to want, in the least-squares sense,
// that keep the layer's order and gaps. Subtracting the minimum offsets turns
// this into isotonic regression, solved by pooling adjacent violators.
func settle(vs []vertex, layer []int, want, u []float64) {
	type pool struct {
		sum   float64
		count int
	}
	offsets := make([]float64, len(layer))
	pools := make([]pool, 0, len(layer))
	for i, v := range layer {
		if i > 0 {
			offsets[i] = offsets[i-1] + (vs[layer[i-1]].breadth+vs[v].breadth)/2 + itemGap
		}
		pools = append(pools, pool{sum: want[i] - offsets[i], count: 1})
		for len(pools) > 1 {
			a, b := pools[len(pools)-2], pools[len(pools)-1]
			if a.sum/float64(a.count) <= b.sum/float64(b.count) {
				break
			}
			pools = append(pools[:len(pools)-2], pool{sum: a.sum + b.sum, count: a.count + b.count})
		}
	}
	i := 0
	for _, p := range pools {
		for range p.count {
			u[layer[i]] = p.sum/float64(p.count) + offsets[i]
			i++
		}
	}
}
