package backup

import "sync"

type Coordinator struct {
	mutex      sync.Mutex
	condition  *sync.Cond
	paused     bool
	generation uint64
	active     int
}

func NewCoordinator() *Coordinator {
	coordinator := &Coordinator{}
	coordinator.condition = sync.NewCond(&coordinator.mutex)
	return coordinator
}

func (c *Coordinator) Generation() uint64 {
	if c == nil {
		return 0
	}
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if c.paused {
		return c.generation + 1
	}
	return c.generation
}

func (c *Coordinator) BeginMutation(generation uint64) (func(), bool) {
	if c == nil {
		return func() {}, true
	}
	c.mutex.Lock()
	if c.paused || c.generation != generation {
		c.mutex.Unlock()
		return nil, false
	}
	c.active++
	c.mutex.Unlock()
	return c.finish, true
}

func (c *Coordinator) BeginDelivery() (func(), bool) {
	if c == nil {
		return func() {}, true
	}
	c.mutex.Lock()
	if c.paused {
		c.mutex.Unlock()
		return nil, false
	}
	c.active++
	c.mutex.Unlock()
	return c.finish, true
}

func (c *Coordinator) Exclusive(operation func() error) error {
	if c == nil {
		return operation()
	}
	c.mutex.Lock()
	for c.paused {
		c.condition.Wait()
	}
	c.paused = true
	c.generation++
	for c.active > 0 {
		c.condition.Wait()
	}
	c.mutex.Unlock()

	defer func() {
		c.mutex.Lock()
		c.paused = false
		c.condition.Broadcast()
		c.mutex.Unlock()
	}()
	return operation()
}

func (c *Coordinator) finish() {
	c.mutex.Lock()
	c.active--
	if c.active == 0 {
		c.condition.Broadcast()
	}
	c.mutex.Unlock()
}
